//go:build !js

// The SQL Stores' Push record: one row in the push table.

package store

import "github.com/tomoram/code-central/domain"

// pushFormat is the first format with the Push record.
const pushFormat = 67

func (r sqlReader) Push() domain.Push {
	doc, ok := r.scanDoc(`SELECT doc FROM push WHERE id = 1`)
	if !ok {
		return domain.Push{}
	}
	var f pushFile
	if err := loadDoc("push document", doc, &f); err != nil {
		r.fail(err)
		return domain.Push{}
	}
	p, lerr := pushOf(f)
	if lerr != nil {
		r.fail(inDoc("push document", lerr))
		return domain.Push{}
	}
	return p
}

func (w *sqlWriter) PutPush(p domain.Push) error {
	if err := p.Check(); err != nil {
		return err
	}
	if err := w.begin("", false); err != nil {
		return err
	}
	doc, err := jsonDoc(pushFileOf(p))
	if err != nil {
		return err
	}
	if err := w.exec(`INSERT INTO push (id, doc) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET doc = excluded.doc`, string(doc)); err != nil {
		return err
	}
	w.wrote = true
	return nil
}

// exportPush writes the Push record, if the database's format has one.
func (x *exporter) exportPush(format int) {
	if format < pushFormat {
		return
	}
	x.rows(`SELECT doc FROM push WHERE id = 1`, func(scan func(...any) error) error {
		var doc []byte
		if err := scan(&doc); err != nil {
			return err
		}
		return x.yamlFile(pushName, doc, nil)
	})
}
