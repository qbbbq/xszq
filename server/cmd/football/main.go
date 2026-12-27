package main

import (
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"football/internal/api"
	"football/internal/catalogio"
	"football/internal/game"
	"github.com/gin-gonic/gin"
	driver "github.com/go-sql-driver/mysql"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func mysqlConfig() (*driver.Config, error) {
	host, port := os.Getenv("DB_HOST"), os.Getenv("DB_PORT")
	if port == "" {
		port = "3306"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	cfg := driver.NewConfig()
	cfg.User, cfg.Passwd, cfg.DBName = os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), os.Getenv("DB_NAME")
	if err != nil || n == 0 || host == "" || cfg.User == "" || cfg.Passwd == "" || cfg.DBName == "" {
		return nil, errors.New("请检查 DB_HOST、DB_PORT、DB_USER、DB_PASSWORD 和 DB_NAME")
	}
	if socket, local := strings.CutPrefix(host, "unix:"); local {
		if !strings.HasPrefix(socket, "/") || os.Getenv("DB_PORT") != "" {
			return nil, errors.New("本机 MySQL 套接字须指定绝对路径且不设置 DB_PORT")
		}
		cfg.Net, cfg.Addr = "unix", socket
	} else {
		cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(host, port)
		cfg.TLSConfig = "true"
	}
	cfg.ParseTime = true
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 5*time.Second, 10*time.Second, 10*time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4"}
	return cfg, nil
}

func openDemo(path string) (*gorm.DB, error) {
	db, err := gorm.Open(gormlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(1)
	return db, nil
}

const defaultPort = "18080"

func localAddress() (string, error) {
	port := os.Getenv("CLUB_PORT")
	if port == "" {
		port = defaultPort
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return "", errors.New("CLUB_PORT 必须是 1～65535 的端口")
	}
	return net.JoinHostPort("127.0.0.1", port), nil
}

func adminOptions() api.AdminOptions {
	dir := os.Getenv("ADMIN_WEB_DIR")
	if dir == "" {
		dir = "../admin/dist"
	}
	return api.AdminOptions{Username: os.Getenv("ADMIN_USERNAME"), Password: os.Getenv("ADMIN_PASSWORD"), WebDir: dir, DrawAccess: os.Getenv("ADMIN_DRAW_ACCESS")}
}

func run(demo, migrate bool) error {
	return runMode(demo, migrate, false)
}

func runMode(demo, migrate, starter bool) error {
	if demo && migrate {
		return errors.New("演示模式不可与远程迁移同时使用")
	}
	var db *gorm.DB
	var err error
	if demo {
		db, err = openDemo("football-demo.db")
	} else {
		cfg, e := mysqlConfig()
		if e != nil {
			return e
		}
		db, err = gorm.Open(mysql.New(mysql.Config{DSNConfig: cfg}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	}
	if err != nil {
		return errors.New("数据库打开失败，请检查配置、访问权限和证书")
	}
	pool, err := db.DB()
	if err != nil {
		return errors.New("数据库连接池不可用")
	}
	defer pool.Close()
	if !demo {
		pool.SetMaxOpenConns(12)
		pool.SetConnMaxLifetime(3 * time.Minute)
	}
	if starter {
		return game.UpgradeStarterOnly(db)
	}
	if demo || migrate {
		if err := game.Migrate(db); err != nil {
			return err
		}
		if migrate {
			log.Print("数据库迁移成功")
			return nil
		}
	}
	if err := game.CheckItemSchema(db); err != nil {
		return err
	}
	gin.SetMode(gin.ReleaseMode)
	addr, err := localAddress()
	if err != nil {
		return err
	}
	service := game.New(db, demo)
	srv := http.Server{Addr: addr, Handler: api.New(service, adminOptions()), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	log.Printf("本机接口 http://%s/v1/，演示模式：%t", srv.Addr, demo)
	log.Printf("后台页面 http://%s/admin/（需配置 ADMIN_USERNAME 和 ADMIN_PASSWORD）", srv.Addr)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			if err := service.TickLeague(time.Now()); err != nil {
				log.Print("联赛推进未完成，将自动重试，请检查报名、补位与赛程状态")
			}
			if err := service.SettleNations(); err != nil {
				log.Printf("国家挑战赛结算未完成，将自动重试：%v", err)
			}
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()
	err = srv.Serve(ln)
	close(stop)
	<-stopped
	return err
}

func command(args []string) error {
	fs := flag.NewFlagSet("football", flag.ContinueOnError)
	demo := fs.Bool("demo", false, "独立本机演示库，含测试卡片")
	migrate := fs.Bool("migrate", false, "初始化已配置的 MySQL 库后退出")
	starter := fs.Bool("upgrade-starter", false, "仅升级已有 MySQL 的新手点券和道具 110、111，须同时确认 -offline")
	var o catalogio.Options
	fs.StringVar(&o.Mode, "catalog", "", "本机 SQLite: preflight 或 upgrade")
	fs.StringVar(&o.DB, "db", "", "已有 SQLite 文件")
	fs.StringVar(&o.Report, "report", "", "新建 JSON 报告")
	fs.StringVar(&o.Backup, "backup", "", "新建备份路径，同时保存 .exe 和 .json")
	fs.StringVar(&o.Trial, "dry-run", "", "新建升级演练库路径")
	fs.StringVar(&o.Exe, "old-exe", "", "匹配旧库的程序路径")
	fs.StringVar(&o.Hash, "old-sha256", "", "已核实的旧程序 SHA-256")
	fs.StringVar(&o.InputHash, "input-sha256", "", "已审阅预检报告的 input_sha256")
	fs.BoolVar(&o.Offline, "offline", false, "确认已停止服务并禁止写入")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	if *starter {
		onlyUpgrade := true
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "upgrade-starter" && f.Name != "offline" {
				onlyUpgrade = false
			}
		})
		if !o.Offline || !onlyUpgrade {
			return errors.New("仅支持停服后独立执行 -upgrade-starter -offline")
		}
		return runMode(false, false, true)
	}
	var normal, offline bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "demo" || f.Name == "migrate" {
			normal = true
		} else {
			offline = true
		}
	})
	if offline {
		if normal {
			return errors.New("catalog commands cannot start a service or migrate MySQL")
		}
		return catalogio.Run(o)
	}
	return run(*demo, *migrate)
}

func main() {
	if err := command(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}
