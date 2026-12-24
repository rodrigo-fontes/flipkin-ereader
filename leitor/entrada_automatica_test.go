package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Roda o script do job em uma pasta de teste sem chamar serviços do aparelho.
func TestEntradaAutomaticaRespeitaBloqueio(t *testing.T) {
	data, err := os.ReadFile("../kindle/extensions/flipkin-reader/flipkin-reader.conf")
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(data), "\nscript\n")
	body, _, end := strings.Cut(body, "\nend script")
	if !ok || !end {
		t.Fatal("job sem script")
	}
	for _, tc := range []struct {
		name                        string
		early, locked, late, launch bool
	}{
		{"normal", false, false, false, true},
		{"antecipada", true, false, false, true},
		{"bloqueio", false, true, false, false},
		{"bloqueio antecipado", true, true, false, false},
		{"bloqueio durante espera", false, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			flag := filepath.Join(dir, "protecao")
			write := func(name, contents string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write("automatico", "")
			write("leitor", "")
			write("iniciar.sh", `touch "$2/abriu"`)
			if tc.locked {
				write("protecao", "")
			}
			if tc.early {
				write("abertura-antecipada", "")
			}
			script := strings.NewReplacer("/mnt/us/extensions/flipkin-reader", dir, "/var/local/system/userpasswdenabled", flag, "/var/local/system", dir, "/tmp/flipkin-reader-", dir+"/job-").Replace(body)
			script = strings.ReplaceAll(script, "lipc-wait-event", "esperar")
			prelude := `status() { echo 'kppmainapp start/running'; }
pidof() { :; }
timeout() { :; }
sleep() { :; }
esperar() { :; }
`
			if tc.late {
				prelude += "esperar() { touch '" + flag + "'; }\n"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "/bin/sh", "-c", prelude+script)
			cmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin")
			if err := cmd.Run(); err != nil {
				log, _ := os.ReadFile(filepath.Join(dir, "job-boot.log"))
				t.Log(string(log))
				t.Fatal(err)
			}
			_, err := os.Stat(filepath.Join(dir, "abriu"))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if (err == nil) != tc.launch {
				t.Fatalf("iniciou=%t, esperado=%t", err == nil, tc.launch)
			}
		})
	}
}

// Exercita somente a seleção de revisões. Não executa a rotina de instalação.
func TestEntradaAutomaticaRevisoesConhecidas(t *testing.T) {
	data, err := os.ReadFile("../kindle/extensions/flipkin-reader/configurar-entrada.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(data), `case "$(cksum < "$destino")" in`)
	body, _, end := strings.Cut(body, "esac")
	if !ok || !end {
		t.Fatal("lista de revisões ausente")
	}
	for _, tc := range []struct {
		sum    string
		accept bool
	}{
		{"395439865 2800", true}, {"4197131068 644", true},
		{"395439866 2800", false}, {"395439865 2799", false},
	} {
		cmd := exec.Command("/bin/sh", "-c", `case "$1" in `+body+"esac", "revisao", tc.sum)
		if err := cmd.Run(); (err == nil) != tc.accept {
			t.Errorf("revisão %q, aceita=%t: %v", tc.sum, tc.accept, err)
		}
	}
}
