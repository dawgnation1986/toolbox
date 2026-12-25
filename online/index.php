<?php
declare(strict_types=1);

header('Content-Type: text/html; charset=utf-8');
header("Content-Security-Policy: default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; img-src 'self' data:; style-src 'self'; script-src 'self' https://static.cloudflareinsights.com; connect-src 'self' https://cloudflareinsights.com");
header('X-Content-Type-Options: nosniff');
header('X-Frame-Options: DENY');
header('Referrer-Policy: no-referrer');
$toolboxVersion = '1.3.1';
$configFile = __DIR__ . '/config.php';
if (is_file($configFile)) {
    $cfg = @include $configFile;
    if (is_array($cfg) && !empty($cfg['toolbox_version'])) {
        $clean = preg_replace('/[^0-9.]/', '', (string) $cfg['toolbox_version']);
        if ($clean !== '') {
            $toolboxVersion = $clean;
        }
    }
}
$toolboxVersionHtml = htmlspecialchars($toolboxVersion, ENT_QUOTES, 'UTF-8');
?><!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>在线安装 · Miyuku Toolbox</title>
  <meta name="description" content="填写 SSH 主机、端口、账号和密码，由官网通过 SSH 在线安装或卸载 Miyuku Toolbox。">
  <link rel="icon" href="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect width='32' height='32' rx='8' fill='%232563eb'/%3E%3Cpath d='M8 11l5 5-5 5M17 21h7' fill='none' stroke='%23fff' stroke-width='3' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E">
  <link rel="stylesheet" href="style.css">
</head>
<body>
<header class="topbar">
  <div class="wrap topbar-inner">
    <a class="brand" href="https://toolbox.miyuku.dpdns.org/">
      <span class="brand-mark" aria-hidden="true">
        <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="3"></rect><path d="M7 9l3 3-3 3M13 15h4"></path></svg>
      </span>
      <span class="brand-text">MIYUKU <em>TOOLBOX</em></span>
    </a>
    <nav class="topnav" aria-label="主导航">
      <a href="https://toolbox.miyuku.dpdns.org/">官网首页</a>
      <a href="https://github.com/dawgnation1986/toolbox" target="_blank" rel="noopener">GitHub</a>
    </nav>
  </div>
</header>

<main>
  <section class="hero">
    <div class="wrap">
      <p class="eyebrow">SSH ONLINE INSTALLER</p>
      <h1>填 SSH，剩下的交给我们</h1>
      <p class="lead">输入你的 Linux 云服务器 SSH 信息，官网通过 SSH 直接在线安装或卸载 <strong>Miyuku Toolbox</strong>。无需手动敲命令，任务进度实时回显。</p>
      <ul class="chips" aria-label="特点">
        <li>固定官方版本 v<?= $toolboxVersionHtml ?></li>
        <li>不保存 SSH 密码</li>
        <li>支持 amd64 / arm64</li>
        <li>安装 / 卸载 / 清除配置</li>
      </ul>
    </div>
  </section>

  <section class="wrap layout">
    <div class="card form-card">
      <div class="card-head">
        <h2>在线安装 / 卸载</h2>
        <p>仅支持拥有管理权限的 Linux 服务器</p>
      </div>

      <form id="job-form" novalidate>
        <div class="field-grid">
          <div class="field field-wide">
            <label for="host">服务器 IP 或域名</label>
            <input id="host" name="host" type="text" inputmode="url" autocomplete="off" placeholder="例如 203.0.113.10 或 server.example.com" required maxlength="253">
          </div>
          <div class="field field-narrow">
            <label for="port">SSH 端口</label>
            <input id="port" name="port" type="number" inputmode="numeric" min="1" max="65535" value="22" required>
          </div>
          <div class="field">
            <label for="ssh_user">SSH 账号</label>
            <input id="ssh_user" name="ssh_user" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" value="root" required maxlength="32">
          </div>
          <div class="field">
            <label for="password">SSH 密码</label>
            <input id="password" name="password" type="password" autocomplete="new-password" placeholder="仅用于本次任务，不写入数据库" required maxlength="200">
          </div>
        </div>

        <fieldset class="actions">
          <legend>选择操作</legend>
          <label class="choice">
            <input type="radio" name="action" value="install" checked>
            <span class="choice-body">
              <strong>安装 / 升级 Toolbox</strong>
              <small>上传官方 v<?= $toolboxVersionHtml ?> 安装包并替换现有版本</small>
            </span>
          </label>
          <label class="choice">
            <input type="radio" name="action" value="uninstall">
            <span class="choice-body">
              <strong>卸载 Toolbox</strong>
              <small>停止服务并移除 /usr/local/bin/toolbox 与 tb</small>
            </span>
          </label>
        </fieldset>

        <div class="options">
          <label class="check" id="panel-option">
            <input type="checkbox" id="enable_panel" name="enable_panel" checked>
            <span>
              <strong>安装后开启 Web 管理面板</strong>
              <small>监听 0.0.0.0:8848；需要 root 或 sudo 权限，随机密码会显示在任务日志中</small>
            </span>
          </label>
          <label class="check danger-check" id="purge-option" hidden>
            <input type="checkbox" id="purge" name="purge">
            <span>
              <strong>同时清除配置与备份</strong>
              <small>删除 /etc/toolbox 与 /var/backups/toolbox，不可恢复</small>
            </span>
          </label>
        </div>

        <div class="captcha-row">
          <div class="captcha-box">
            <span class="captcha-label">人机验证</span>
            <strong id="captcha-question">加载中…</strong>
            <button type="button" class="link-btn" id="captcha-refresh">换一题</button>
          </div>
          <label class="sr-only" for="captcha_answer">验证码答案</label>
          <input id="captcha_answer" name="captcha_answer" type="text" inputmode="numeric" autocomplete="off" placeholder="输入计算结果" required maxlength="3">
        </div>

        <p class="form-error" id="form-error" role="alert" hidden></p>

        <button type="submit" class="submit-btn" id="submit-btn">
          <span class="btn-label">开始在线安装</span>
          <span class="btn-spinner" aria-hidden="true"></span>
        </button>
        <p class="form-note">提交即表示你确认拥有该服务器的管理权限。任务通常需要 10–40 秒。</p>
      </form>
    </div>

    <aside class="side">
      <section class="card info-card">
        <h2>安装流程</h2>
        <ol class="steps-list">
          <li><span>1</span><div><strong>SSH 登录</strong><small>校验账号、密码与服务器系统架构</small></div></li>
          <li><span>2</span><div><strong>上传官方安装包</strong><small>通过 SFTP 传到 /tmp 并校验系统类型</small></div></li>
          <li><span>3</span><div><strong>安装 / 卸载</strong><small>替换二进制、重启 systemd 服务；可选开启面板</small></div></li>
          <li><span>4</span><div><strong>回显结果</strong><small>任务日志实时更新，完成后可直接访问面板</small></div></li>
        </ol>
      </section>

      <section class="card info-card">
        <h2>安全说明</h2>
        <ul class="dot-list">
          <li>SSH 密码不写入数据库、不落盘，仅保存在当次任务的内存中，任务结束后即释放。</li>
          <li>仅执行本站内置的固定安装 / 卸载脚本，不接受自定义命令。</li>
          <li>目标仅允许公网 IP 或解析到公网 IP 的域名，拒绝内网与保留地址。</li>
          <li>每 IP 每小时最多 8 次任务，含人机验证与频率限制。</li>
          <li>建议使用 root 账号，或可免密 / 可输入密码的 sudo 账号。</li>
        </ul>
      </section>

      <section class="card info-card">
        <h2>也可以手动卸载</h2>
        <p class="small">保留配置：</p>
        <div class="cmd"><code>curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/uninstall.sh | sudo sh</code><button type="button" class="copy-btn" data-copy="curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/uninstall.sh | sudo sh">复制</button></div>
        <p class="small">连同配置与备份一起清除：</p>
        <div class="cmd"><code>curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/uninstall.sh | sudo env TOOLBOX_PURGE=1 sh</code><button type="button" class="copy-btn" data-copy="curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/uninstall.sh | sudo env TOOLBOX_PURGE=1 sh">复制</button></div>
      </section>
    </aside>
  </section>

  <section class="wrap result-wrap" id="result-wrap" hidden>
    <div class="card result-card">
      <div class="result-head">
        <div>
          <p class="eyebrow">TASK STATUS</p>
          <h2 id="result-title">任务进度</h2>
        </div>
        <span class="status-badge" id="status-badge" data-state="running">进行中</span>
      </div>
      <p class="result-meta" id="result-meta"></p>
      <p class="result-step" id="result-step">正在提交任务…</p>
      <pre class="log" id="result-log" aria-live="polite"></pre>
      <div class="result-actions">
        <button type="button" class="ghost-btn" id="new-job-btn">再提交一个任务</button>
      </div>
    </div>
  </section>
</main>

<footer class="footer">
  <div class="wrap footer-inner">
    <span>Miyuku Toolbox · 单文件 Linux 云服务器工具箱</span>
    <span><a href="https://toolbox.miyuku.dpdns.org/">返回官网</a> · <a href="https://github.com/dawgnation1986/toolbox" target="_blank" rel="noopener">GitHub</a></span>
  </div>
</footer>

<dialog id="confirm-dialog" class="confirm-dialog">
  <form method="dialog">
    <h2 id="confirm-title">确认卸载 Toolbox？</h2>
    <p id="confirm-text"></p>
    <div class="dialog-actions">
      <button type="button" class="ghost-btn" id="confirm-cancel">取消</button>
      <button type="button" class="danger-btn" id="confirm-ok">确认卸载</button>
    </div>
  </form>
</dialog>

<script src="app.js"></script>
</body>
</html>