package pdfmerger_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/momotombodevs/laravel-go/pdfmerger"
)

func TestSettingsThatCantWorkStopTheApplication(t *testing.T) {
	tests := []struct {
		name   string
		env    map[string]string
		merger *pdfmerger.Merger
		want   string
	}{
		{"a max file size of zero", map[string]string{"PDFMERGER_MAX_FILE_SIZE": "0"}, pdfmerger.New(), "PDFMERGER_MAX_FILE_SIZE"},
		{"a negative max file size", map[string]string{"PDFMERGER_MAX_FILE_SIZE": "-1"}, pdfmerger.New(), "PDFMERGER_MAX_FILE_SIZE"},
		{"a max file size that isn't a number", map[string]string{"PDFMERGER_MAX_FILE_SIZE": "lots"}, pdfmerger.New(), "PDFMERGER_MAX_FILE_SIZE"},
		{"an empty file name", nil, pdfmerger.New(func(cfg *pdfmerger.Config) { cfg.FileName = "" }), "PDFMERGER_FILE_NAME"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(tt.env),
				Packages: []laravel.Package{tt.merger},
			})

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want an error naming %s", err, tt.want)
			}
		})
	}
}
