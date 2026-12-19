package config

import (
	"os"
	"gopkg.in/yaml.v3"
)

type AppConfig struct {
	Name              string `yaml:"name" json:"name"`
	Subtitle          string `yaml:"subtitle" json:"subtitle"`
	Port              int    `yaml:"port" json:"-"`
	Environment       string `yaml:"environment" json:"environment"`
	ThemePrimaryColor string `yaml:"theme_primary_color" json:"theme_primary_color"`
	LogoApp           string `yaml:"logo_app" json:"-"`
	LogoInstituto     string `yaml:"logo_instituto" json:"-"`
}

type PostgresConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	DBName   string `yaml:"dbname"`
	Schema   string `yaml:"schema"`
	SSLMode  string `yaml:"sslmode"`
}

type MongoConfig struct {
	URI      string `yaml:"uri"`
	Database string `yaml:"database"`
}

type RabbitConfig struct {
	URI          string `yaml:"uri"`
	Exchange     string `yaml:"exchange"`
	QueueAlertas string `yaml:"queue_alertas"`
}

type ServicioInternet struct {
	ID              string `yaml:"id" json:"id"`
	Nombre          string `yaml:"nombre" json:"nombre"`
	Proveedor       string `yaml:"proveedor" json:"proveedor"`
	NumeroCuenta    string `yaml:"numero_cuenta" json:"numero_cuenta"`
	TelefonoSoporte string `yaml:"telefono_soporte" json:"telefono_soporte"`
	AnchoBanda      string `yaml:"ancho_banda" json:"ancho_banda"`
	Activo          bool   `yaml:"activo" json:"activo"`
}

type ExtremoL2L struct {
	Nombre string `yaml:"nombre" json:"nombre"`
	IP     string `yaml:"ip" json:"ip"`
}

type EnlaceL2L struct {
	ID                    string     `yaml:"id" json:"id"`
	Nombre                string     `yaml:"nombre" json:"nombre"`
	Proveedor             string     `yaml:"proveedor" json:"proveedor"`
	IdentificadorEnlace   string     `yaml:"identificador_enlace" json:"identificador_enlace"`
	TelefonoSoporte       string     `yaml:"telefono_soporte" json:"telefono_soporte"`
	ExtremoLocal          ExtremoL2L `yaml:"extremo_local" json:"extremo_local"`
	ExtremoRemoto         ExtremoL2L `yaml:"extremo_remoto" json:"extremo_remoto"`
	IntervaloPingSegundos int        `yaml:"intervalo_ping_segundos" json:"intervalo_ping_segundos"`
	Activo                bool       `yaml:"activo" json:"activo"`
}

type Config struct {
	App                AppConfig          `yaml:"app" json:"app"`
	Database           struct {
		Postgres PostgresConfig `yaml:"postgres"`
		MongoDB  MongoConfig    `yaml:"mongodb"`
	} `yaml:"database" json:"-"`
	RabbitMQ           RabbitConfig       `yaml:"rabbitmq" json:"-"`
	ServiciosInternet  []ServicioInternet `yaml:"servicios_internet" json:"servicios_internet"`
	EnlacesL2L         []EnlaceL2L        `yaml:"enlaces_l2l" json:"enlaces_l2l"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}