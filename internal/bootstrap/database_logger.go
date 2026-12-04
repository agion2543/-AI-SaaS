package bootstrap

import (
	"io"
	"log"
	"os"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// SafeGORMConfig prevents routine SQL and bound values (phone numbers,
// password hashes, tokens and customer data) from reaching service logs.
// Warnings/errors remain visible, but queries stay parameterized.
func SafeGORMConfig() *gorm.Config {
	return safeGORMConfig(os.Stdout)
}

func safeGORMConfig(writer io.Writer) *gorm.Config {
	return &gorm.Config{
		Logger: gormlogger.New(
			log.New(writer, "\r\n", log.LstdFlags),
			gormlogger.Config{
				SlowThreshold:             500 * time.Millisecond,
				LogLevel:                  gormlogger.Warn,
				IgnoreRecordNotFoundError: true,
				ParameterizedQueries:      true,
				Colorful:                  false,
			},
		),
	}
}
