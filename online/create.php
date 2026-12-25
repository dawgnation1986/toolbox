<?php
declare(strict_types=1);

header('X-Content-Type-Options: nosniff');
require __DIR__ . '/lib.php';

if (($_SERVER['REQUEST_METHOD'] ?? '') !== 'POST') {
    online_fail('请求方法不正确', 405);
}

$autoload = __DIR__ . '/vendor/autoload.php';
if (!is_file($autoload)) {
    online_fail('在线安装服务尚未完成依赖安装', 500);
}
require $autoload;

$raw = file_get_contents('php://input');
$input = json_decode((string) $raw, true);
if (!is_array($input)) {
    online_fail('请求内容格式不正确');
}

if (!online_captcha_verify((string) ($input['captcha_token'] ?? ''), (string) ($input['captcha_answer'] ?? ''))) {
    online_fail('验证码不正确或已过期，请刷新后重试', 422);
}

$action = (string) ($input['action'] ?? 'install');
if (!in_array($action, ['install', 'uninstall'], true)) {
    online_fail('不支持的操作类型');
}

$hostCheck = online_host_check((string) ($input['host'] ?? ''));
if (!$hostCheck['ok']) {
    online_fail($hostCheck['error']);
}

$port = filter_var($input['port'] ?? 22, FILTER_VALIDATE_INT, ['options' => ['min_range' => 1, 'max_range' => 65535]]);
if ($port === false) {
    online_fail('SSH 端口必须是 1-65535 之间的整数');
}

$sshUser = trim((string) ($input['ssh_user'] ?? ''));
if (!preg_match('/^[A-Za-z0-9._-]{1,32}$/', $sshUser)) {
    online_fail('SSH 用户名格式不正确');
}

$password = (string) ($input['password'] ?? '');
if ($password === '' || strlen($password) > 200 || str_contains($password, "\0")) {
    online_fail('请填写正确的 SSH 密码');
}

$enablePanel = $action === 'install' && !empty($input['enable_panel']);
$purge = $action === 'uninstall' && !empty($input['purge']);

try {
    $cfg = online_config();
    $pdo = online_db();
    $ip = online_client_ip();
    $now = date('Y-m-d H:i:s');

    if (random_int(1, 20) === 1) {
        $st = $pdo->prepare('DELETE FROM online_install_jobs WHERE created_at < ? LIMIT 200');
        $st->execute([date('Y-m-d H:i:s', time() - 7 * 86400)]);
    }

    $hourAgo = date('Y-m-d H:i:s', time() - 3600);
    $st = $pdo->prepare('SELECT COUNT(*) FROM online_install_jobs WHERE client_ip = ? AND created_at >= ?');
    $st->execute([$ip, $hourAgo]);
    if ((int) $st->fetchColumn() >= (int) ($cfg['rate_per_ip_hour'] ?? 8)) {
        online_fail('当前 IP 提交过于频繁，请一小时后再试', 429);
    }

    $st = $pdo->prepare('SELECT COUNT(*) FROM online_install_jobs WHERE created_at >= ?');
    $st->execute([$hourAgo]);
    if ((int) $st->fetchColumn() >= (int) ($cfg['rate_global_hour'] ?? 60)) {
        online_fail('当前在线安装任务较多，请稍后再试', 429);
    }

    $st = $pdo->prepare('SELECT COUNT(*) FROM online_install_jobs WHERE client_ip = ? AND created_at >= ?');
    $st->execute([$ip, date('Y-m-d H:i:s', time() - 8)]);
    if ((int) $st->fetchColumn() > 0) {
        online_fail('操作太快了，请等待几秒后再试', 429);
    }

    $id = bin2hex(random_bytes(16));
    $job = [
        'id' => $id,
        'host' => $hostCheck['display'],
        'target_ip' => $hostCheck['ip'],
        'port' => (int) $port,
        'ssh_user' => $sshUser,
        'action' => $action,
        'enable_panel' => $enablePanel ? 1 : 0,
        'purge' => $purge ? 1 : 0,
        'password' => $password,
    ];
    $st = $pdo->prepare('INSERT INTO online_install_jobs (id, host, target_ip, port, ssh_user, action, enable_panel, purge_config, status, step, log, client_ip, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)');
    $st->execute([
        $id,
        $job['host'],
        $job['target_ip'],
        $job['port'],
        $job['ssh_user'],
        $action,
        $job['enable_panel'],
        $job['purge'],
        'queued',
        '排队中',
        '',
        $ip,
        $now,
        $now,
    ]);
} catch (Throwable $e) {
    online_fail('服务暂时不可用，请稍后再试', 500);
}

ignore_user_abort(true);
set_time_limit(0);

$body = json_encode(['ok' => true, 'id' => $id], JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES);
http_response_code(200);
header('Content-Type: application/json; charset=utf-8');
header('Cache-Control: no-store');
header('X-Content-Type-Options: nosniff');
header('Content-Length: ' . strlen($body));
while (ob_get_level() > 0) {
    ob_end_flush();
}
echo $body;
if (function_exists('fastcgi_finish_request')) {
    fastcgi_finish_request();
} else {
    flush();
}

try {
    online_run_job($id, $job);
} catch (Throwable $e) {
    try {
        online_job_save($id, [
            'status' => 'failed',
            'step' => '执行失败',
            'log' => '[失败] 内部错误：' . online_clean_text($e->getMessage(), 500),
        ]);
    } catch (Throwable $e2) {
    }
}
exit;