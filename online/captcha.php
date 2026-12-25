<?php
declare(strict_types=1);

require __DIR__ . '/lib.php';

try {
    $captcha = online_captcha_new();
    online_json_out(['ok' => true, 'question' => $captcha['question'], 'token' => $captcha['token']]);
} catch (Throwable $e) {
    online_fail('验证码服务暂时不可用', 500);
}