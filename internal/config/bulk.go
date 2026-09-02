package config

import "github.com/spf13/viper"

type BulkConfig struct {
	MaxBatchSize int `mapstructure:"max_batch_size"`
}

// setBulkDefaults configures the default settings for the bulk operations.
func setBulkDefaults(v *viper.Viper) {
	v.SetDefault("bulk.max_batch_size", 100)
}
