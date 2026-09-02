package config

import (
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestBulkConfig_Defaults(t *testing.T) {
	v := viper.New()
	setBulkDefaults(v)

	assert.Equal(t, 100, v.GetInt("bulk.max_batch_size"))
}
