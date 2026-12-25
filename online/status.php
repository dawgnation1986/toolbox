<?php
declare(strict_types=1);

require __DIR__ . '/lib.php';

$id = (string) ($_GET['id'] ?? '');
if (!preg_match('/^[a-f0-9]{32}$/', $id)) {
    online_fail('任务编号不正确', 400);
}

try {
    $st = online_db()->prepare('SELECT id, host, port, ssh_user, action, enable_panel, purge_config, arch, status, step, log, created_at, updated_at FROM online_install_jobs WHERE id = ? LIMIT 1');
    $st->execute([$id]);
    $row = $st->fetch();
    if (!$row) {
        online_fail('任务不存在或已被清理', 404);
    }
    online_json_out([
        'ok' => true,
        'job' => [
            'id' => $row['id'],
            'host' => $row['host'],
            'port' => (int) $row['port'],
            'ssh_user' => $row['ssh_user'],
            'action' => $row['action'],
            'enable_panel' => (bool) $row['enable_panel'],
            'purge' => (bool) $row['purge_config'],
            'arch' => $row['arch'],
            'status' => $row['status'],
            'step' => $row['step'],
            'log' => (string) ($row['log'] ?? ''),
            'created_at' => $row['created_at'],
            'updated_at' => $row['updated_at'],
        ],
    ]);
} catch (Throwable $e) {
    online_fail('查询任务失败，请稍后再试', 500);
}