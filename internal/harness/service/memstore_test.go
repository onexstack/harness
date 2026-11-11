// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import "code.feizaonet.com/ai/harness/internal/harness/store"

// memStore is the slice of the state store stop writes to. Nothing here needs
// history, so only the rows are kept. It lives outside stop_test.go, which is
// unix-only, because logscan_test.go — which builds everywhere — uses it too.
type memStore struct {
	rows map[string]*store.LocalService
}

func (m *memStore) GetLocalService(name string) (*store.LocalService, error) {
	if row, ok := m.rows[name]; ok {
		return row, nil
	}
	return nil, store.ErrNotFound
}

func (m *memStore) ListLocalServices() (map[string]*store.LocalService, error) {
	return m.rows, nil
}

func (m *memStore) PutLocalService(row *store.LocalService) error {
	if m.rows == nil {
		m.rows = map[string]*store.LocalService{}
	}
	m.rows[row.Name] = row
	return nil
}

func (m *memStore) AppendServiceEvent(*store.ServiceEvent) error { return nil }

func (m *memStore) ListServiceEvents(string, int) ([]store.ServiceEvent, error) {
	return nil, nil
}
