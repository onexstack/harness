// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package feishu

import "testing"

func TestParseAppPair(t *testing.T) {
	tests := []struct {
		raw       string
		appID     string
		appSecret string
		wantErr   bool
	}{
		{"cli_123:sec_456", "cli_123", "sec_456", false},
		{"cli_123:", "", "", true},
		{":sec_456", "", "", true},
		{"no-colon", "", "", true},
	}
	for _, tt := range tests {
		appID, appSecret, err := parseAppPair(tt.raw)
		if (err != nil) != tt.wantErr {
			t.Errorf("parseAppPair(%q) err = %v, wantErr %v", tt.raw, err, tt.wantErr)
			continue
		}
		if appID != tt.appID || appSecret != tt.appSecret {
			t.Errorf("parseAppPair(%q) = (%q,%q), want (%q,%q)", tt.raw, appID, appSecret, tt.appID, tt.appSecret)
		}
	}
}

func TestResolveInputs(t *testing.T) {
	tests := []struct {
		name       string
		mode       string
		app        string
		appID      string
		appSecret  string
		wantID     string
		wantSecret string
		wantErr    bool
	}{
		{"app pair", modeBind, "a:b", "", "", "a", "b", false},
		{"separate flags", modeBind, "", "a", "b", "a", "b", false},
		{"bind missing", modeBind, "", "", "", "", "", true},
		{"both app and flags", modeBind, "a:b", "c", "d", "", "", true},
		{"partial flags", modeBind, "", "a", "", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, secret, err := resolveInputs(tt.mode, tt.app, tt.appID, tt.appSecret)
			if (err != nil) != tt.wantErr {
				t.Fatalf("resolveInputs err = %v, wantErr %v", err, tt.wantErr)
			}
			if id != tt.wantID || secret != tt.wantSecret {
				t.Errorf("resolveInputs = (%q,%q), want (%q,%q)", id, secret, tt.wantID, tt.wantSecret)
			}
		})
	}
}

func TestNormalizePlatformType(t *testing.T) {
	if got, err := normalizePlatformType(" Feishu "); err != nil || got != "feishu" {
		t.Errorf("normalizePlatformType(Feishu) = (%q,%v), want (feishu,nil)", got, err)
	}
	if _, err := normalizePlatformType("wechat"); err == nil {
		t.Errorf("normalizePlatformType(wechat) should error")
	}
	if got, err := normalizePlatformType(""); err != nil || got != "" {
		t.Errorf("normalizePlatformType(\"\") = (%q,%v), want (\"\",nil)", got, err)
	}
}
