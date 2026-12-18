package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStopBootProgressBar(t *testing.T) {
	for _, test := range []struct {
		name          string
		marker        bool
		status        string
		stop          string
		wantRequested bool
		wantResult    string
		wantErr       bool
	}{
		{
			name:       "serviço ativo sem marcador da barra",
			status:     "echo 'bootactions start/running, process 5'",
			wantResult: "marcador da barra ausente (bootactions start/running, process 5)",
		},
		{
			name: "serviço já encerrado", marker: true,
			status: "echo 'bootactions stop/waiting'", wantResult: "serviço já encerrado",
		},
		{
			name: "espera pelo encerramento", marker: true,
			status:        `if [ -f "$REQUEST" ]; then echo 'bootactions stop/waiting'; else echo 'bootactions start/running, process 5'; fi`,
			stop:          ":",
			wantRequested: true, wantResult: "serviço observado encerrado após o pedido do FlipKin Reader",
		},
		{
			name: "erro do serviço", marker: true,
			status:        "echo 'bootactions start/running, process 5'",
			stop:          "exit 1",
			wantRequested: true, wantErr: true,
		},
		{
			name: "serviço consta encerrado após erro na solicitação", marker: true,
			status:        `if [ -f "$REQUEST" ]; then echo 'bootactions stop/waiting'; else echo 'bootactions start/running, process 5'; fi`,
			stop:          "exit 1",
			wantRequested: true, wantResult: "serviço observado encerrado após erro na solicitação",
		},
		{
			name: "serviço encerra mesmo com a chamada LIPC travada", marker: true,
			status:        `if [ -f "$REQUEST" ]; then echo 'bootactions stop/waiting'; else echo 'bootactions start/running, process 5'; fi`,
			stop:          "exec /bin/sleep 10",
			wantRequested: true, wantResult: "serviço observado encerrado após erro na solicitação",
		},
		{
			name: "serviço não encerra", marker: true,
			status:        "echo 'bootactions start/running, process 5'",
			stop:          ":",
			wantRequested: true, wantErr: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "KPP_SPLASH_STARTED")
			if test.marker {
				if err := os.WriteFile(marker, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			request := filepath.Join(dir, "request")
			t.Setenv("REQUEST", request)
			t.Setenv("PATH", dir)
			for name, script := range map[string]string{
				"initctl":       `[ "$*" = "status bootactions" ] || exit 2` + "\n" + test.status,
				"lipc-set-prop": `[ "$*" = "com.lab126.bootactions stop 1" ] || exit 2` + "\n" + `printf x >> "$REQUEST"` + "\n" + test.stop,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			result, err := stopBootProgressBar(ctx, marker)
			if result != test.wantResult || (err != nil) != test.wantErr {
				t.Fatalf("resultado = %q, erro = %v", result, err)
			}
			data, err := os.ReadFile(request)
			if test.wantRequested {
				if err != nil || string(data) != "x" {
					t.Fatalf("esperava uma solicitação, recebi %q, erro = %v", data, err)
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("esperava nenhuma solicitação, recebi %q, erro = %v", data, err)
			}
		})
	}
}
