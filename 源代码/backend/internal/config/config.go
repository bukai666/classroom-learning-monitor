package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Config struct {
	App struct {
		Port           int      `yaml:"port"`
		JWTSecret      string   `yaml:"jwt_secret"`
		JWTAccessHours int      `yaml:"jwt_access_hours"`
		JWTRefreshDays int      `yaml:"jwt_refresh_days"`
		UploadDir      string   `yaml:"upload_dir"`
		CORSOrigins    []string `yaml:"cors_origins"`
		SMSProvider    string   `yaml:"sms_provider"`
		OAuthProvider  string   `yaml:"oauth_provider"`
		FrontendOrigin string   `yaml:"frontend_origin"`
	} `yaml:"app"`
	OAuth OAuth `yaml:"oauth"`
	SMTP  SMTP  `yaml:"smtp"`
	MySQL MySQL `yaml:"mysql"`
}

type SMTP struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	From     string `yaml:"from"`
}

type OAuthApp struct {
	AppID       string `yaml:"app_id"`
	AppSecret   string `yaml:"app_secret"`
	RedirectURI string `yaml:"redirect_uri"`
}

type OAuth struct {
	WeChat OAuthApp `yaml:"wechat"`
	QQ     OAuthApp `yaml:"qq"`
}

type MySQL struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Database string `yaml:"database"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
}

func Load(path string) (*Config, error) {
	if env := os.Getenv("CONFIG_PATH"); env != "" {
		path = env
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if v := os.Getenv("MYSQL_HOST"); v != "" {
		cfg.MySQL.Host = v
	}
	if v := os.Getenv("MYSQL_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.MySQL.Port = p
		}
	}
	if v := os.Getenv("MYSQL_DATABASE"); v != "" {
		cfg.MySQL.Database = v
	}
	if v := os.Getenv("MYSQL_USER"); v != "" {
		cfg.MySQL.User = v
	}
	if v := os.Getenv("MYSQL_PASSWORD"); v != "" {
		cfg.MySQL.Password = v
	}
	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		cfg.App.JWTSecret = secret
	}
	if v := os.Getenv("WECHAT_APP_ID"); v != "" {
		cfg.OAuth.WeChat.AppID = v
	}
	if v := os.Getenv("WECHAT_APP_SECRET"); v != "" {
		cfg.OAuth.WeChat.AppSecret = v
	}
	if v := os.Getenv("QQ_APP_ID"); v != "" {
		cfg.OAuth.QQ.AppID = v
	}
	if v := os.Getenv("QQ_APP_SECRET"); v != "" {
		cfg.OAuth.QQ.AppSecret = v
	}
	if v := os.Getenv("SMTP_HOST"); v != "" {
		cfg.SMTP.Host = v
	}
	if v := os.Getenv("SMTP_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.SMTP.Port = p
		}
	}
	if v := os.Getenv("SMTP_USER"); v != "" {
		cfg.SMTP.User = v
	}
	if v := os.Getenv("SMTP_PASSWORD"); v != "" {
		cfg.SMTP.Password = v
	}
	if v := os.Getenv("SMTP_FROM"); v != "" {
		cfg.SMTP.From = v
	}
	if cfg.App.FrontendOrigin == "" {
		cfg.App.FrontendOrigin = "http://localhost:5173"
	}
	if cfg.App.Port == 0 {
		cfg.App.Port = 8080
	}
	if cfg.App.JWTAccessHours == 0 {
		cfg.App.JWTAccessHours = 2
	}
	if cfg.App.JWTRefreshDays == 0 {
		cfg.App.JWTRefreshDays = 7
	}
	if cfg.App.UploadDir == "" {
		cfg.App.UploadDir = filepath.Join(".", "uploads")
	}
	if cfg.MySQL.Host == "" {
		cfg.MySQL.Host = "127.0.0.1"
	}
	if cfg.MySQL.Port == 0 {
		cfg.MySQL.Port = 3306
	}
	if cfg.MySQL.Database == "" {
		cfg.MySQL.Database = "prose_class_monitor"
	}
	return &cfg, nil
}

func (c *Config) MySQLDSN() (string, error) {
	if c.MySQL.User == "" || c.MySQL.Password == "" {
		return "", fmt.Errorf("请在 configs/config.yaml 填写 mysql.user 和 mysql.password，或设置环境变量 MYSQL_USER / MYSQL_PASSWORD")
	}
	user := url.UserPassword(c.MySQL.User, c.MySQL.Password)
	return fmt.Sprintf("%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=%s",
		user.String(), c.MySQL.Host, c.MySQL.Port, c.MySQL.Database, url.QueryEscape("Asia/Shanghai")), nil
}
