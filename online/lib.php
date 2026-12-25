<?php
declare(strict_types=1);

if (PHP_SAPI !== 'cli' && realpath($_SERVER['SCRIPT_FILENAME'] ?? '') === __FILE__) {
    http_response_code(404);
    exit;
}

use phpseclib3\Net\SFTP;
use phpseclib3\Net\SSH2;

function online_config(): array
{
    static $cfg = null;
    if ($cfg === null) {
        $path = __DIR__ . '/config.php';
        if (!is_file($path)) {
            throw new RuntimeException('在线安装服务尚未配置');
        }
        $cfg = require $path;
        date_default_timezone_set('Asia/Shanghai');
    }
    return $cfg;
}

function online_db(): PDO
{
    static $pdo = null;
    if ($pdo === null) {
        $c = online_config();
        $dsn = sprintf('mysql:host=%s;port=%d;dbname=%s;charset=utf8mb4', $c['db_host'], $c['db_port'] ?? 3306, $c['db_name']);
        $pdo = new PDO($dsn, $c['db_user'], $c['db_pass'], [
            PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
            PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
            PDO::ATTR_EMULATE_PREPARES => false,
        ]);
    }
    return $pdo;
}

function online_json_out(array $data, int $code = 200): void
{
    http_response_code($code);
    header('Content-Type: application/json; charset=utf-8');
    header('Cache-Control: no-store');
    header('X-Content-Type-Options: nosniff');
    echo json_encode($data, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES);
    exit;
}

function online_fail(string $message, int $code = 400): void
{
    online_json_out(['ok' => false, 'error' => $message], $code);
}

function online_client_ip(): string
{
    $ip = $_SERVER['HTTP_CF_CONNECTING_IP'] ?? $_SERVER['REMOTE_ADDR'] ?? '';
    return filter_var($ip, FILTER_VALIDATE_IP) ? $ip : '0.0.0.0';
}

function online_b64url_encode(string $data): string
{
    return rtrim(strtr(base64_encode($data), '+/', '-_'), '=');
}

function online_b64url_decode(string $data): string
{
    $pad = strlen($data) % 4;
    if ($pad > 0) {
        $data .= str_repeat('=', 4 - $pad);
    }
    $out = base64_decode(strtr($data, '-_', '+/'), true);
    return $out === false ? '' : $out;
}

function online_captcha_new(): array
{
    $cfg = online_config();
    $a = random_int(3, 9);
    $b = random_int(2, 9);
    $payload = online_b64url_encode(json_encode([
        'h' => hash_hmac('sha256', (string) ($a + $b), $cfg['hmac_secret']),
        'e' => time() + 600,
        'n' => bin2hex(random_bytes(6)),
    ], JSON_UNESCAPED_SLASHES));
    $sig = hash_hmac('sha256', $payload, $cfg['hmac_secret']);
    return ['question' => "{$a} + {$b} = ?", 'token' => $payload . '.' . $sig];
}

function online_captcha_verify(string $token, string $answer): bool
{
    $cfg = online_config();
    $parts = explode('.', $token);
    if (count($parts) !== 2) {
        return false;
    }
    [$payload, $sig] = $parts;
    $expect = hash_hmac('sha256', $payload, $cfg['hmac_secret']);
    if (!hash_equals($expect, $sig)) {
        return false;
    }
    $data = json_decode(online_b64url_decode($payload), true);
    if (!is_array($data) || (int) ($data['e'] ?? 0) < time()) {
        return false;
    }
    $answer = trim($answer);
    if (!preg_match('/^\d{1,3}$/', $answer)) {
        return false;
    }
    return hash_equals((string) ($data['h'] ?? ''), hash_hmac('sha256', $answer, $cfg['hmac_secret']));
}

function online_is_public_ip(string $ip): bool
{
    if (!filter_var($ip, FILTER_VALIDATE_IP)) {
        return false;
    }
    return filter_var($ip, FILTER_VALIDATE_IP, FILTER_FLAG_NO_PRIV_RANGE | FILTER_FLAG_NO_RES_RANGE) !== false;
}

function online_host_check(string $host): array
{
    $host = rtrim(strtolower(trim($host)), '.');
    if ($host === '') {
        return ['ok' => false, 'error' => '请填写服务器 IP 或域名'];
    }
    if ($host === 'localhost' || $host === 'toolbox.miyuku.dpdns.org') {
        return ['ok' => false, 'error' => '不能填写本站服务器地址'];
    }
    if (filter_var($host, FILTER_VALIDATE_IP)) {
        if (!online_is_public_ip($host)) {
            return ['ok' => false, 'error' => '仅支持公网 IP 地址'];
        }
        return ['ok' => true, 'ip' => $host, 'display' => $host];
    }
    if (strlen($host) > 253 || !preg_match('/^(?=.{1,253}$)([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/', $host)) {
        return ['ok' => false, 'error' => '服务器地址格式不正确'];
    }
    if (str_ends_with($host, '.local') || str_ends_with($host, '.internal') || str_ends_with($host, '.localhost')) {
        return ['ok' => false, 'error' => '请填写公网服务器地址'];
    }
    $ips = @gethostbynamel($host);
    if (!$ips) {
        return ['ok' => false, 'error' => '域名无法解析到 IPv4 地址，请直接填写服务器 IP'];
    }
    foreach ($ips as $ip) {
        if (online_is_public_ip($ip)) {
            return ['ok' => true, 'ip' => $ip, 'display' => $host];
        }
    }
    return ['ok' => false, 'error' => '域名解析到内网或保留地址，已拒绝'];
}

function online_clean_text(string $text, int $max = 24000): string
{
    $text = str_replace("\0", '', $text);
    if (!mb_check_encoding($text, 'UTF-8')) {
        $text = mb_convert_encoding($text, 'UTF-8', 'UTF-8');
    }
    if (mb_strlen($text, 'UTF-8') > $max) {
        $text = mb_substr($text, -$max, null, 'UTF-8');
    }
    return $text;
}

function online_job_save(string $id, array $fields): void
{
    if (!$fields) {
        return;
    }
    $fields['updated_at'] = date('Y-m-d H:i:s');
    $sets = [];
    $vals = [];
    foreach ($fields as $key => $value) {
        $sets[] = "`{$key}` = ?";
        $vals[] = $value;
    }
    $vals[] = $id;
    $st = online_db()->prepare('UPDATE online_install_jobs SET ' . implode(', ', $sets) . ' WHERE id = ?');
    $st->execute($vals);
}

function online_install_script(string $id, bool $enablePanel): string
{
    $tar = '/tmp/toolbox-online-' . $id . '.tar.gz';
    $work = '/tmp/toolbox-online-' . $id;
    $script = <<<'SH'
set -u
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
TAR="__TAR__"
WORK="__WORK__"
cleanup() { rm -rf "$WORK" "$TAR"; }
trap cleanup EXIT
rm -rf "$WORK"
mkdir -p "$WORK" || { echo "无法创建临时目录"; exit 1; }
tar -xzf "$TAR" -C "$WORK" || { echo "解压安装包失败"; exit 1; }
if [ ! -s "$WORK/toolbox" ]; then
  echo "安装包内容异常";
  exit 1;
fi
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl stop toolbox.service >/dev/null 2>&1 || true
fi
install -m 0755 "$WORK/toolbox" /usr/local/bin/toolbox.new || { echo "写入 /usr/local/bin 失败（需要 root 或 sudo 权限）"; exit 1; }
mv -f /usr/local/bin/toolbox.new /usr/local/bin/toolbox || { echo "替换二进制失败"; exit 1; }
ln -sf toolbox /usr/local/bin/tb 2>/dev/null || true
echo "Miyuku Toolbox 已安装: $(/usr/local/bin/toolbox version 2>&1)"
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  if [ -f /etc/systemd/system/toolbox.service ]; then
    systemctl start toolbox.service >/dev/null 2>&1 || true
  fi
fi
if [ "__ENABLE__" = "1" ]; then
  echo "---- 开启 Web 管理面板（0.0.0.0:8848）----"
  /usr/local/bin/toolbox panel enable --listen 0.0.0.0 --port 8848 2>&1 || true
elif [ -f /etc/toolbox/config.json ] && grep -Eq '"enabled"[[:space:]]*:[[:space:]]*true' /etc/toolbox/config.json; then
  echo "---- 检测到已有面板配置，恢复 systemd 服务托管 ----"
  /usr/local/bin/toolbox panel enable 2>&1 || true
fi
echo "---- 面板状态 ----"
/usr/local/bin/toolbox panel status 2>&1 | head -n 14 || true
exit 0
SH;
    return str_replace(['__TAR__', '__WORK__', '__ENABLE__'], [$tar, $work, $enablePanel ? '1' : '0'], $script);
}

function online_run_job(string $id, array $job): void
{
    $log = '';
    $redact = static function (string $text) use ($job): string {
        if (($job['password'] ?? '') !== '') {
            $text = str_replace($job['password'], '******', $text);
        }
        return online_clean_text($text);
    };
    $save = static function (string $status, string $step, ?string $append = null) use ($id, &$log, $redact): void {
        if ($append !== null && $append !== '') {
            $chunk = $redact($append);
            $log .= ($log === '' ? '' : "\n") . $chunk;
            if (strlen($log) > 28000) {
                $log = substr($log, -28000);
            }
        }
        online_job_save($id, ['status' => $status, 'step' => $step, 'log' => $log]);
    };
    $fail = static function (string $msg) use ($save, $redact): void {
        $save('failed', '执行失败', '[失败] ' . $redact($msg));
    };

    $save('running', '正在连接 SSH', '[' . date('H:i:s') . '] 目标 ' . $job['target_ip'] . ':' . $job['port'] . '，账号 ' . $job['ssh_user']);
    $ssh = null;
    $sftp = null;
    try {
        $ssh = new SSH2($job['target_ip'], (int) $job['port'], 10);
        try {
            $logged = $ssh->login($job['ssh_user'], $job['password']);
        } catch (Throwable $e) {
            $msg = $e->getMessage();
            if (preg_match('/Cannot connect|timed out|refused|unreachable|getaddrinfo/i', $msg)) {
                $fail('SSH 连接失败：无法连接到 ' . $job['target_ip'] . ':' . $job['port'] . '（连接超时或端口未开放）。请确认服务器在线、SSH 端口正确、防火墙或安全组已放行，并且 sshd 正在运行。');
            } else {
                $fail('SSH 连接失败：' . $msg);
            }
            return;
        }
        if (!$logged) {
            $errors = $ssh->getErrors();
            $hint = $errors ? implode('; ', array_slice($errors, 0, 3)) : '请检查端口、账号、密码，或服务器是否允许 SSH 密码登录';
            $fail('SSH 登录失败：' . $hint);
            return;
        }
        $ssh->setTimeout(60);

        $save('running', '正在检测服务器环境');
        $info = (string) $ssh->exec('printf "OS=%s\n" "$(uname -s)"; printf "ARCH=%s\n" "$(uname -m)"; printf "UID=%s\n" "$(id -u)"');
        $meta = [];
        foreach (preg_split('/\r?\n/', $info) as $line) {
            if (str_contains($line, '=')) {
                [$k, $v] = explode('=', $line, 2);
                $meta[trim($k)] = trim($v);
            }
        }
        $os = $meta['OS'] ?? '';
        $machine = $meta['ARCH'] ?? '';
        $uid = $meta['UID'] ?? '';
        if (strcasecmp($os, 'Linux') !== 0) {
            $fail('只支持 Linux 服务器（当前系统：' . ($os ?: '未知') . '）');
            return;
        }
        if (in_array($machine, ['x86_64', 'amd64'], true)) {
            $arch = 'amd64';
        } elseif (in_array($machine, ['aarch64', 'arm64'], true)) {
            $arch = 'arm64';
        } else {
            $fail('不支持的 CPU 架构：' . ($machine ?: '未知') . '（仅支持 x86_64 / aarch64）');
            return;
        }
        online_job_save($id, ['arch' => $arch]);
        $isRoot = ($uid === '0');
        $save('running', $isRoot ? '已连接（root），正在准备传输' : '已连接（普通用户，将使用 sudo）', '[' . date('H:i:s') . '] 系统 ' . $os . ' / ' . $machine . '，权限 ' . ($isRoot ? 'root' : 'sudo'));

        $sftp = new SFTP($job['target_ip'], (int) $job['port'], 10);
        try {
            $sftpLogged = $sftp->login($job['ssh_user'], $job['password']);
        } catch (Throwable $e) {
            $sftpLogged = false;
        }
        if (!$sftpLogged) {
            $fail('SFTP 连接失败：无法通过 SSH 建立文件传输连接，请检查 SSH 端口、账号密码与服务器状态。');
            return;
        }
        $sftp->setTimeout(60);

        $remoteScript = '/tmp/toolbox-online-' . $id . '.sh';
        $remoteFiles = [$remoteScript];
        if ($job['action'] === 'uninstall') {
            $localScript = __DIR__ . '/downloads/uninstall.sh';
            if (!is_file($localScript)) {
                $fail('服务器缺少卸载脚本');
                return;
            }
            $script = 'export TOOLBOX_PURGE=' . ($job['purge'] ? '1' : '0') . "\n" . file_get_contents($localScript);
            if (!$sftp->put($remoteScript, $script, SFTP::SOURCE_STRING)) {
                $fail('上传卸载脚本失败');
                return;
            }
            $save('running', '正在卸载 Toolbox', '[' . date('H:i:s') . '] 已连接，开始卸载 Toolbox' . ($job['purge'] ? '（同时清除配置与备份）' : '（保留配置）'));
        } else {
            $version = (string) online_config()['toolbox_version'];
            $localPkg = __DIR__ . '/downloads/toolbox_' . $version . '_linux_' . $arch . '.tar.gz';
            if (!is_file($localPkg)) {
                $fail('服务器缺少对应架构（' . $arch . '）的安装包');
                return;
            }
            $remoteTar = '/tmp/toolbox-online-' . $id . '.tar.gz';
            $remoteFiles[] = $remoteTar;
            $save('running', '正在上传安装包', '[' . date('H:i:s') . '] 识别到架构 ' . $arch . '，上传安装包（' . round(filesize($localPkg) / 1048576, 2) . ' MB）…');
            if (!$sftp->put($remoteTar, $localPkg, SFTP::SOURCE_LOCAL_FILE)) {
                $err = $sftp->getLastSFTPError();
                $fail('SFTP 上传安装包失败' . ($err ? '：' . $err : ''));
                return;
            }
            $script = online_install_script($id, !empty($job['enable_panel']));
            if (!$sftp->put($remoteScript, $script, SFTP::SOURCE_STRING)) {
                $fail('上传安装脚本失败');
                return;
            }
            $save('running', '正在安装 Toolbox', '[' . date('H:i:s') . '] 安装包已上传，开始安装 Miyuku Toolbox v' . $version . '…');
        }
        $sftp->chmod(0700, $remoteScript);

        $prefix = '';
        if (!$isRoot) {
            $b64 = base64_encode($job['password']);
            $prefix = "printf '%s' " . escapeshellarg($b64) . " | base64 -d | sudo -S -p '' ";
        }
        $out = (string) $ssh->exec($prefix . 'bash ' . escapeshellarg($remoteScript) . ' 2>&1');
        $exit = (int) $ssh->getExitStatus();
        if (trim($out) !== '') {
            $save('running', '正在处理远程输出', "---------- 远程输出 ----------\n" . trim($out) . "\n------------------------------");
        }
        if ($exit === 0) {
            $done = $job['action'] === 'uninstall' ? '卸载完成' : '安装完成';
            $save('done', $done, '[' . date('H:i:s') . '] ' . $done . '（退出码 0）');
        } else {
            $fail('远程脚本退出码 ' . $exit . '，请查看上方日志');
        }

        try {
            $ssh->exec('rm -f ' . implode(' ', array_map('escapeshellarg', $remoteFiles)));
        } catch (Throwable $e) {
        }
    } catch (Throwable $e) {
        $fail('连接或执行异常：' . $e->getMessage());
    } finally {
        if ($ssh instanceof SSH2) {
            try {
                $ssh->disconnect();
            } catch (Throwable $e) {
            }
        }
    }
}