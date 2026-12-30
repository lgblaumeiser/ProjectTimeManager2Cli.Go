// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package docker

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config"
)

type Options struct {
	Config       config.Config
	Home         string
	ReadyURL     string
	Timeout      time.Duration
	PollInterval time.Duration
	ReadyProbe   func(context.Context, string) error
}

type Lifecycle struct {
	commander Commander
	opts      Options
}

func NewLifecycle(commander Commander, opts Options) *Lifecycle {
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 500 * time.Millisecond
	}
	if opts.Home == "" {
		if home, err := os.UserHomeDir(); err == nil {
			opts.Home = filepath.Join(home, ".ptm")
		}
	}
	if opts.ReadyURL == "" {
		opts.ReadyURL = strings.TrimRight(opts.Config.APIURL, "/") + "/licenses"
	}
	if opts.ReadyProbe == nil {
		opts.ReadyProbe = defaultReadyProbe
	}
	return &Lifecycle{commander: commander, opts: opts}
}

func defaultReadyProbe(ctx context.Context, url string) error {
	client := &http.Client{Timeout: 750 * time.Millisecond}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("not ready")
	}
	return nil
}

func (l *Lifecycle) composeFile() (string, error) {
	if l.opts.Config.ComposeFile != "" {
		return l.opts.Config.ComposeFile, nil
	}
	path := filepath.Join(l.opts.Home, "compose.yaml")
	if err := os.MkdirAll(l.opts.Home, 0700); err != nil {
		return "", fmt.Errorf("unable to prepare local backend directory")
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.WriteFile(path, []byte(defaultCompose), 0600); err != nil {
			return "", fmt.Errorf("unable to prepare local backend configuration")
		}
	}
	return path, nil
}

func (l *Lifecycle) prepare() (string, []string, error) {
	if err := os.MkdirAll(filepath.Join(l.opts.Home, "backend-data"), 0700); err != nil {
		return "", nil, fmt.Errorf("unable to prepare backend data")
	}
	if err := os.MkdirAll(filepath.Join(l.opts.Home, "pocket-id-data"), 0700); err != nil {
		return "", nil, fmt.Errorf("unable to prepare identity data")
	}
	composeFile, err := l.composeFile()
	if err != nil {
		return "", nil, err
	}
	keyFile := filepath.Join(l.opts.Home, "pocket-id-key")
	if _, err := os.Stat(keyFile); os.IsNotExist(err) {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return "", nil, fmt.Errorf("unable to prepare identity secret")
		}
		if err := os.WriteFile(keyFile, []byte(fmt.Sprintf("%x", key)), 0600); err != nil {
			return "", nil, fmt.Errorf("unable to prepare identity secret")
		}
	}
	if err := ensureJWKSFiles(l.opts.Home); err != nil {
		return "", nil, fmt.Errorf("unable to prepare JWKS proxy")
	}
	if err := os.WriteFile(filepath.Join(l.opts.Home, "jwks-nginx.conf"), []byte(jwksNginx), 0600); err != nil {
		return "", nil, fmt.Errorf("unable to prepare JWKS proxy")
	}
	image := strings.TrimSpace(l.opts.Config.BackendImage)
	env := []string{
		"PTM_HOME=" + l.opts.Home,
		"PTM_BACKEND_IMAGE=" + image,
		"PTM_API_URL=" + l.opts.Config.APIURL,
		"PTM_ISSUER=" + l.opts.Config.Issuer,
		"PTM_AUDIENCE=" + l.opts.Config.Audience,
		"PTM_SCOPE=ptm:access",
		"APP_URL=" + l.opts.Config.Issuer,
	}
	return composeFile, env, nil
}

func (l *Lifecycle) Start(ctx context.Context) error {
	if strings.TrimSpace(l.opts.Config.BackendImage) == "" {
		return fmt.Errorf("Docker lifecycle failed: backend image is not configured; set backend.image, PTM_BACKEND_IMAGE, or --image")
	}
	composeFile, env, err := l.prepare()
	if err != nil {
		return err
	}
	if l.opts.Config.BackendImage != "" {
		if err := l.commander.Pull(ctx, l.opts.Config.BackendImage); err != nil {
			return fmt.Errorf("Docker image pull failed")
		}
	}
	if err := l.commander.ComposeUp(ctx, composeFile, l.projectName(), env); err != nil {
		return fmt.Errorf("Docker lifecycle failed: unable to start the backend stack")
	}
	deadline := time.NewTimer(l.opts.Timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(l.opts.PollInterval)
	defer ticker.Stop()
	for {
		probeCtx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
		err := l.opts.ReadyProbe(probeCtx, l.opts.ReadyURL)
		cancel()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("backend readiness timeout")
		case <-deadline.C:
			return fmt.Errorf("backend readiness timeout")
		case <-ticker.C:
		}
	}
}

func (l *Lifecycle) Stop(ctx context.Context) error {
	composeFile, env, err := l.prepare()
	if err != nil {
		return err
	}
	if err := l.commander.ComposeStop(ctx, composeFile, l.projectName(), env); err != nil {
		return fmt.Errorf("Docker lifecycle failed: unable to stop the backend stack")
	}
	return nil
}

func (l *Lifecycle) Status(ctx context.Context) (string, error) {
	composeFile, env, err := l.prepare()
	if err != nil {
		return "", err
	}
	status, err := l.commander.Status(ctx, composeFile, l.projectName(), env)
	if err != nil {
		return "", fmt.Errorf("Docker lifecycle failed: unable to inspect the backend stack")
	}
	return status, nil
}

func (l *Lifecycle) Logs(ctx context.Context, follow bool) (string, error) {
	composeFile, env, err := l.prepare()
	if err != nil {
		return "", err
	}
	logs, err := l.commander.Logs(ctx, composeFile, l.projectName(), env, follow)
	if err != nil {
		return "", fmt.Errorf("Docker lifecycle failed: unable to read backend logs")
	}
	return logs, nil
}

func (l *Lifecycle) StreamLogs(ctx context.Context, follow bool, stdout, stderr io.Writer) error {
	composeFile, env, err := l.prepare()
	if err != nil {
		return err
	}
	if streaming, ok := l.commander.(StreamingCommander); ok {
		if err := streaming.StreamLogs(ctx, composeFile, l.projectName(), env, follow, stdout, stderr); err != nil {
			return fmt.Errorf("Docker lifecycle failed: unable to read backend logs")
		}
		return nil
	}
	logs, err := l.commander.Logs(ctx, composeFile, l.projectName(), env, follow)
	if err != nil {
		return fmt.Errorf("Docker lifecycle failed: unable to read backend logs")
	}
	if _, err := io.WriteString(stdout, logs); err != nil {
		return fmt.Errorf("Docker lifecycle failed: unable to write backend logs")
	}
	return nil
}

func (l *Lifecycle) projectName() string {
	if strings.TrimSpace(l.opts.Config.ProjectName) == "" {
		return "ptm"
	}
	return l.opts.Config.ProjectName
}

func ensureJWKSFiles(home string) error {
	caKey := filepath.Join(home, "jwks-ca.key")
	caCert := filepath.Join(home, "jwks-ca.crt")
	serverKey := filepath.Join(home, "jwks-server.key")
	serverCert := filepath.Join(home, "jwks-server.crt")
	if fileExists(caKey) && fileExists(caCert) && fileExists(serverKey) && fileExists(serverCert) {
		return nil
	}
	ca, caKeyPair, err := newCertificateAuthority()
	if err != nil {
		return err
	}
	serverKeyPair, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return err
	}
	tmpl := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "jwks-proxy"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(365 * 24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: []string{"jwks-proxy"}}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, ca, &serverKeyPair.PublicKey, caKeyPair)
	if err != nil {
		return err
	}
	if err := writePEM(caKey, caKeyPair, "RSA PRIVATE KEY", 0600); err != nil {
		return err
	}
	if err := writeCert(caCert, ca.Raw, 0600); err != nil {
		return err
	}
	if err := writePEM(serverKey, serverKeyPair, "RSA PRIVATE KEY", 0600); err != nil {
		return err
	}
	if err := writeCert(serverCert, der, 0600); err != nil {
		return err
	}
	return nil
}

func newCertificateAuthority() (*x509.Certificate, *rsa.PrivateKey, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	tmpl := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "PTM local JWKS CA"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(3650 * 24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}
	return parsed, key, nil
}

func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }
func writePEM(path string, key *rsa.PrivateKey, typ string, mode os.FileMode) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: x509.MarshalPKCS1PrivateKey(key)}), mode)
}
func writeCert(path string, der []byte, mode os.FileMode) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), mode)
}

const defaultCompose = `services:
  pocket-id:
    image: ghcr.io/pocket-id/pocket-id:v3.5.0
    restart: unless-stopped
    environment:
      APP_URL: ${APP_URL:-http://localhost:1411}
      ENCRYPTION_KEY_FILE: /run/secrets/pocket_id_key
    secrets:
      - pocket_id_key
    volumes:
      - ${PTM_HOME}/pocket-id-data:/app/data
      - ${PTM_HOME}/pocket-id-cache:/app/cache
    ports:
      - "127.0.0.1:1411:1411"
    networks:
      - identity
      - provider-access

  ptm:
    image: ${PTM_BACKEND_IMAGE:?Set PTM_BACKEND_IMAGE}
    restart: unless-stopped
    environment:
      PTM_LISTEN_ADDR: 0.0.0.0:8080
      PTM_DATABASE: /data/ptm.db
      PTM_ISSUER: ${APP_URL:-http://localhost:1411}
      PTM_JWKS_URL: https://jwks-proxy:8443/.well-known/jwks.json
      SSL_CERT_FILE: /run/secrets/jwks_ca
      PTM_AUDIENCE: ${PTM_AUDIENCE:-ptm-api}
      PTM_SCOPE: ${PTM_SCOPE:-ptm:access}
      PTM_USER_CLAIM: principal_type
      PTM_USER_CLAIM_VALUE: user
      PTM_JWT_ALGORITHM: RS256
    volumes:
      - ${PTM_HOME}/backend-data:/data
    secrets:
      - jwks_ca
    ports:
      - "127.0.0.1:8080:8080"
    networks:
      - backend

  jwks-proxy:
    image: nginx:1.29.5-alpine
    restart: unless-stopped
    entrypoint: [nginx, -g, "daemon off;"]
    volumes:
      - ${PTM_HOME}/jwks-nginx.conf:/etc/nginx/nginx.conf:ro
    secrets:
      - jwks_cert
      - jwks_key
    networks:
      - backend
      - identity

networks:
  backend:
  identity:
    internal: true
  provider-access:

secrets:
  pocket_id_key:
    file: ${PTM_HOME}/pocket-id-key
  jwks_ca:
    file: ${PTM_HOME}/jwks-ca.crt
  jwks_cert:
    file: ${PTM_HOME}/jwks-server.crt
  jwks_key:
    file: ${PTM_HOME}/jwks-server.key
`

const jwksNginx = `pid /tmp/nginx.pid;
error_log /dev/stderr warn;
events {}
http {
  access_log off;
  server {
    listen 8443 ssl;
    ssl_certificate /run/secrets/jwks_cert;
    ssl_certificate_key /run/secrets/jwks_key;
    ssl_protocols TLSv1.2 TLSv1.3;
    location = /.well-known/jwks.json {
      set $provider pocket-id;
      proxy_pass http://$provider:1411/.well-known/jwks.json;
    }
    location / { return 404; }
  }
}
`
