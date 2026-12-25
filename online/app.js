(() => {
  'use strict';

  const form = document.getElementById('job-form');
  const hostInput = document.getElementById('host');
  const portInput = document.getElementById('port');
  const userInput = document.getElementById('ssh_user');
  const passwordInput = document.getElementById('password');
  const captchaInput = document.getElementById('captcha_answer');
  const captchaQuestion = document.getElementById('captcha-question');
  const captchaRefresh = document.getElementById('captcha-refresh');
  const panelOption = document.getElementById('panel-option');
  const purgeOption = document.getElementById('purge-option');
  const errorBox = document.getElementById('form-error');
  const submitBtn = document.getElementById('submit-btn');
  const resultWrap = document.getElementById('result-wrap');
  const resultTitle = document.getElementById('result-title');
  const resultMeta = document.getElementById('result-meta');
  const resultStep = document.getElementById('result-step');
  const resultLog = document.getElementById('result-log');
  const statusBadge = document.getElementById('status-badge');
  const newJobBtn = document.getElementById('new-job-btn');
  const confirmDialog = document.getElementById('confirm-dialog');
  const confirmText = document.getElementById('confirm-text');
  const confirmCancel = document.getElementById('confirm-cancel');
  const confirmOk = document.getElementById('confirm-ok');

  const state = {
    token: '',
    id: null,
    timer: null,
    deadline: 0,
    submitting: false,
    lastLog: '',
  };

  function currentAction() {
    const checked = form.querySelector('input[name="action"]:checked');
    return checked ? checked.value : 'install';
  }

  function clearError() {
    errorBox.hidden = true;
    errorBox.textContent = '';
  }

  function showError(message) {
    errorBox.textContent = message;
    errorBox.hidden = false;
  }

  function updateActionUI() {
    const action = currentAction();
    panelOption.hidden = action !== 'install';
    purgeOption.hidden = action !== 'uninstall';
    submitBtn.classList.toggle('is-danger', action === 'uninstall');
    if (!state.submitting) {
      submitBtn.querySelector('.btn-label').textContent = action === 'uninstall' ? '开始在线卸载' : '开始在线安装';
    }
  }

  function setSubmitting(value) {
    state.submitting = value;
    submitBtn.disabled = value;
    submitBtn.classList.toggle('loading', value);
    if (value) {
      submitBtn.querySelector('.btn-label').textContent = '正在提交…';
    } else {
      updateActionUI();
    }
  }

  async function refreshCaptcha() {
    captchaRefresh.disabled = true;
    captchaQuestion.textContent = '加载中…';
    try {
      const res = await fetch('captcha.php', { cache: 'no-store' });
      const data = await res.json();
      if (!res.ok || !data.ok) {
        throw new Error(data.error || '加载失败');
      }
      state.token = data.token;
      captchaQuestion.textContent = data.question;
    } catch (err) {
      state.token = '';
      captchaQuestion.textContent = '加载失败，点右侧换一题';
    } finally {
      captchaRefresh.disabled = false;
    }
  }

  function confirmUninstall(host, user, purge) {
    return new Promise((resolve) => {
      let settled = false;
      const finish = (value) => {
        if (settled) return;
        settled = true;
        confirmCancel.removeEventListener('click', onCancel);
        confirmOk.removeEventListener('click', onOk);
        confirmDialog.removeEventListener('cancel', onCancel);
        confirmDialog.removeEventListener('close', onClose);
        if (confirmDialog.open) confirmDialog.close();
        resolve(value);
      };
      const onCancel = (event) => {
        if (event) event.preventDefault();
        finish(false);
      };
      const onOk = () => finish(true);
      const onClose = () => finish(false);
      confirmText.textContent = purge
        ? `将卸载 ${host} 上的 Miyuku Toolbox（SSH 用户 ${user}），并清除 /etc/toolbox、/var/backups/toolbox 及 Toolbox 添加的 sysctl 配置，操作不可恢复。`
        : `将卸载 ${host} 上的 Miyuku Toolbox（SSH 用户 ${user}），停止服务并移除 toolbox / tb 命令，保留配置与备份。`;
      confirmCancel.addEventListener('click', onCancel);
      confirmOk.addEventListener('click', onOk);
      confirmDialog.addEventListener('cancel', onCancel);
      confirmDialog.addEventListener('close', onClose);
      confirmDialog.showModal();
    });
  }

  function setResult(job, payload) {
    const action = job.action || payload.action;
    const status = job.status || 'running';
    resultTitle.textContent = action === 'uninstall' ? '在线卸载任务' : '在线安装任务';
    let badgeText = '进行中';
    let badgeState = 'running';
    if (status === 'done') {
      badgeText = '已完成';
      badgeState = 'done';
    } else if (status === 'failed') {
      badgeText = '失败';
      badgeState = 'failed';
    }
    statusBadge.textContent = badgeText;
    statusBadge.dataset.state = badgeState;
    resultStep.textContent = job.step || '处理中…';
    resultStep.dataset.state = badgeState;

    const metaParts = [
      `${job.host}:${job.port}`,
      `SSH 用户 ${job.ssh_user}`,
      action === 'uninstall' ? '操作：卸载 Toolbox' : '操作：安装 Toolbox',
    ];
    if (action === 'install' && job.enable_panel) metaParts.push('安装后开启 Web 面板');
    if (action === 'uninstall' && job.purge) metaParts.push('同时清除配置');
    if (job.arch) metaParts.push(`架构 ${job.arch}`);
    resultMeta.textContent = metaParts.join(' · ');

    const log = job.log && job.log.length ? job.log : '等待远程输出…';
    if (log !== state.lastLog) {
      state.lastLog = log;
      resultLog.textContent = log;
      resultLog.scrollTop = resultLog.scrollHeight;
    }
  }

  function stopPolling() {
    if (state.timer) {
      clearInterval(state.timer);
      state.timer = null;
    }
  }

  function startPolling(payload) {
    stopPolling();
    state.deadline = Date.now() + 6 * 60 * 1000;
    const tick = async () => {
      if (!state.id) return;
      if (Date.now() > state.deadline) {
        stopPolling();
        setResult({ ...payload, status: 'failed', step: '查询超时', log: `${resultLog.textContent}\n[超时] 任务运行时间过长，请检查服务器或稍后重新提交。` }, payload);
        return;
      }
      try {
        const res = await fetch('status.php?id=' + encodeURIComponent(state.id), { cache: 'no-store' });
        const data = await res.json();
        if (!res.ok || !data.ok) return;
        const job = data.job;
        setResult(job, payload);
        if (job.status === 'done' || job.status === 'failed') {
          stopPolling();
          if (job.status === 'done') {
            passwordInput.value = '';
            captchaInput.value = '';
          }
          await refreshCaptcha();
        }
      } catch (err) {
        // 网络瞬断时继续轮询
      }
    };
    tick();
    state.timer = setInterval(tick, 1400);
  }

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (state.submitting) return;
    clearError();
    if (!form.reportValidity()) return;

    const fd = new FormData(form);
    const action = currentAction();
    const host = String(fd.get('host') || '').trim();
    const port = Number(fd.get('port') || 22);
    const sshUser = String(fd.get('ssh_user') || '').trim();
    const password = String(fd.get('password') || '');
    const captchaAnswer = String(fd.get('captcha_answer') || '').trim();
    const purge = action === 'uninstall' && fd.get('purge') === 'on';

    if (!state.token) {
      showError('验证码尚未加载完成，请点击“换一题”重试');
      await refreshCaptcha();
      return;
    }
    if (!/^\d{1,3}$/.test(captchaAnswer)) {
      showError('请填写人机验证的计算结果');
      captchaInput.focus();
      return;
    }
    if (action === 'uninstall') {
      const ok = await confirmUninstall(host, sshUser, purge);
      if (!ok) return;
    }

    const payload = {
      host,
      port,
      ssh_user: sshUser,
      password,
      action,
      enable_panel: action === 'install' && fd.get('enable_panel') === 'on',
      purge,
      captcha_token: state.token,
      captcha_answer: captchaAnswer,
    };

    setSubmitting(true);
    try {
      const res = await fetch('create.php', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      let data = null;
      try {
        data = await res.json();
      } catch (err) {
        data = null;
      }
      if (!res.ok || !data || !data.ok) {
        showError((data && data.error) || '提交失败，请稍后再试');
        await refreshCaptcha();
        captchaInput.value = '';
        return;
      }
      state.id = data.id;
      state.lastLog = '';
      resultWrap.hidden = false;
      setResult({
        host,
        port,
        ssh_user: sshUser,
        action,
        enable_panel: payload.enable_panel,
        purge: payload.purge,
        status: 'queued',
        step: '任务已创建，正在连接服务器…',
        log: '',
      }, payload);
      captchaInput.value = '';
      resultWrap.scrollIntoView({ behavior: 'smooth', block: 'start' });
      startPolling(payload);
    } catch (err) {
      showError('网络异常，请稍后再试');
      await refreshCaptcha();
    } finally {
      setSubmitting(false);
    }
  });

  form.querySelectorAll('input[name="action"]').forEach((radio) => {
    radio.addEventListener('change', updateActionUI);
  });

  captchaRefresh.addEventListener('click', async () => {
    captchaInput.value = '';
    await refreshCaptcha();
  });

  newJobBtn.addEventListener('click', async () => {
    stopPolling();
    state.id = null;
    state.lastLog = '';
    resultWrap.hidden = true;
    resultLog.textContent = '';
    form.reset();
    updateActionUI();
    clearError();
    await refreshCaptcha();
    window.scrollTo({ top: 0, behavior: 'smooth' });
    hostInput.focus();
  });

  document.querySelectorAll('.copy-btn').forEach((button) => {
    button.addEventListener('click', async () => {
      const text = button.dataset.copy || '';
      let copied = false;
      try {
        await navigator.clipboard.writeText(text);
        copied = true;
      } catch (err) {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.setAttribute('readonly', '');
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        try {
          copied = document.execCommand('copy');
        } catch (e) {
          copied = false;
        }
        document.body.removeChild(ta);
      }
      const original = button.textContent;
      button.textContent = copied ? '已复制' : '复制失败';
      setTimeout(() => {
        button.textContent = original;
      }, 1600);
    });
  });

  updateActionUI();
  refreshCaptcha();
})();