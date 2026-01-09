package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"slices"

	"github.com/go-playground/validator/v10"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/spf13/viper"
)

type application struct {
	cfg    Config
	models Models
	aria2c Aria2c
	logger *slog.Logger
	bot    *bot.Bot
}

type Config struct {
	Telegram Telegram `mapstructure:"telegram" validate:"required"`
	DBName   string   `mapstructure:"db_name" validate:"required"`
	Aria2    Aria2    `mapstructure:"aria2c" validate:"required"`
	Usenet   Usenet   `mapstructure:"usenet" validate:"required"`
}

type Usenet struct {
	NgPostPath string `mapstructure:"ngpost_path" validate:"required"`
	NzbDir     string `mapstructure:"nzb_dir" validate:"required"`
	Config     string `mapstructure:"config" validate:"required"`
}

type Aria2 struct {
	JsonRPC   string `mapstructure:"jsonrpc" validate:"required"`
	WebSocket string `mapstructure:"ws" validate:"required"`
	Token     string `mapstructure:"token" validate:"required"`
}

type Telegram struct {
	BotToken       string `mapstructure:"bot_token" validate:"required"`
	NzbDumpChannel int    `mapstructure:"nzb_dump_chan" validate:"required"`
	Sudoers        []int  `mapstructure:"sudoers" validate:"required"`
}

func main() {
	var cfgFile string
	flag.StringVar(&cfgFile, "conf", "", "Path to configuration file (default: $PWD/.nzbup.yaml)")
	flag.Parse()

	initConfig(cfgFile)

	cfg, err := getAllConfig()
	if err != nil {
		log.Fatal(err)
	}
	db, err := NewDB(cfg.DBName)
	if err != nil {
		log.Panic(err)
	}

	defer func() {
		log.Println("Disconnected from database")
		db.Close()
	}()

	if err := Migrate(cfg.DBName, db); err != nil {
		log.Panic(err)
	}

	app := &application{
		cfg:    cfg,
		models: NewModels(db),
		aria2c: NewAria2c(cfg.Aria2.JsonRPC, cfg.Aria2.Token),
		logger: slog.Default(),
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	b, err := bot.New(app.cfg.Telegram.BotToken)
	if err != nil {
		log.Fatal(err)
	}

	app.bot = b

	go app.startAria2Listener(ctx)
	log.Println("Aria2 WebSocket listener started")

	b.RegisterHandler(bot.HandlerTypeMessageText, "/post", bot.MatchTypePrefix, app.ensureAuthChat(app.postCmd))
	b.RegisterHandler(bot.HandlerTypeMessageText, "/status", bot.MatchTypePrefix, app.ensureAuthChat(app.statusCmd))
	b.RegisterHandler(bot.HandlerTypeMessageText, "/cancel", bot.MatchTypePrefix, app.ensureAuthChat(app.cancelCmd))
	b.RegisterHandler(bot.HandlerTypeMessageText, "/help", bot.MatchTypeExact, app.ensureAuthChat(app.helpCmd))

	me, err := b.GetMe(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Yello, I'm @%s\n", me.Username)

	b.Start(ctx)
}

func (app *application) ensureAuthChat(next bot.HandlerFunc) bot.HandlerFunc {
	return func(ctx context.Context, b *bot.Bot, update *models.Update) {
		if !slices.Contains(app.cfg.Telegram.Sudoers, int(update.Message.Chat.ID)) {
			b.SendMessage(ctx, &bot.SendMessageParams{
				ChatID: update.Message.Chat.ID,
				Text:   "You aren't supposed to do that!!!",
				ReplyParameters: &models.ReplyParameters{
					MessageID: update.Message.ID,
				},
			})
			return
		}
		next(ctx, b, update)
	}
}

// initConfig reads in config file and ENV variables if set.
func initConfig(cfgFile string) {
	if cfgFile != "" {
		// Use config file from the flag.
		viper.SetConfigFile(cfgFile)
	} else {

		// Find current working directory.
		cwd, err := os.Getwd()
		if err != nil {
			log.Fatal(err)
		}

		// Search config in pwd directory with name ".nzbup" (without extension).
		viper.AddConfigPath(cwd)
		viper.SetConfigType("yaml")
		viper.SetConfigName(".nzbup")
	}

	viper.AutomaticEnv() // read in environment variables that match

	// If a config file is found, read it in.
	if err := viper.ReadInConfig(); err == nil {
		fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
	}
}

// getAllConfig unmarshals all loaded configuration into a Config struct.
// It returns the populated Config or an error if unmarshaling fails.
func getAllConfig() (Config, error) {
	var config Config

	// Use Viper to unmarshal configuration values into the config struct
	if err := viper.Unmarshal(&config); err != nil {
		return Config{}, err
	}

	validate := validator.New(validator.WithRequiredStructEnabled())

	if err := validate.Struct(&config); err != nil {
		return Config{}, err
	}

	return config, nil
}
