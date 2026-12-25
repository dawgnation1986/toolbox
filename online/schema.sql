CREATE TABLE IF NOT EXISTS online_install_jobs (
  id VARCHAR(40) NOT NULL PRIMARY KEY,
  host VARCHAR(255) NOT NULL,
  target_ip VARCHAR(64) NOT NULL,
  port INT NOT NULL,
  ssh_user VARCHAR(64) NOT NULL,
  action VARCHAR(16) NOT NULL,
  enable_panel TINYINT(1) NOT NULL DEFAULT 0,
  purge_config TINYINT(1) NOT NULL DEFAULT 0,
  arch VARCHAR(16) NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL DEFAULT 'queued',
  step VARCHAR(120) NOT NULL DEFAULT '排队中',
  log MEDIUMTEXT NULL,
  client_ip VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  KEY idx_ip_time (client_ip, created_at),
  KEY idx_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
