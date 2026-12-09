package main

import (
	"reflect"
	"testing"
)

// TestEveryPortIsBoundOnDiskAndInProcess holds both providers of adapters to
// every port (decision 14): each field of kind interface, func, pointer, map
// or slice is bound by diskAdapters and by inProcessAdapters, so a port
// bound in one driver and not the other fails here. A new field fails it
// until both providers bind it.
func TestEveryPortIsBoundOnDiskAndInProcess(t *testing.T) {
	m := &memory{}
	if err := m.Setup(); err != nil {
		t.Fatal(err)
	}
	for name, provided := range map[string]adapters{"diskAdapters": diskAdapters(), "inProcessAdapters": m.inProcessAdapters()} {
		v := reflect.ValueOf(provided)
		for i := range v.NumField() {
			field := v.Type().Field(i)
			switch field.Type.Kind() {
			case reflect.Interface, reflect.Func, reflect.Pointer, reflect.Map, reflect.Slice:
				if v.Field(i).IsNil() {
					t.Errorf("%s leaves adapters.%s unbound: bind its port there", name, field.Name)
				}
			}
			if field.Type.Kind() == reflect.Map {
				if v.Field(i).Len() == 0 {
					t.Errorf("%s binds nothing in adapters.%s: bind a checker for each row there", name, field.Name)
				}
				for _, key := range v.Field(i).MapKeys() {
					if v.Field(i).MapIndex(key).IsNil() {
						t.Errorf("%s leaves %s of adapters.%s unbound: bind its checker there", name, key, field.Name)
					}
				}
			}
		}
	}
}

// TestInProcessAdaptersBindEveryRowOfTheTable holds both providers to a checker for each
// row of the analyzer table, by the row's name.
func TestInProcessAdaptersBindEveryRowOfTheTable(t *testing.T) {
	m := &memory{}
	if err := m.Setup(); err != nil {
		t.Fatal(err)
	}
	for driver, provided := range map[string]adapters{"diskAdapters": diskAdapters(), "inProcessAdapters": m.inProcessAdapters()} {
		for _, name := range analyzerNames {
			if analyzerBindings(t, provided)[name] == nil {
				t.Errorf("%s binds no checker for the row %s", driver, name)
			}
		}
	}
}

// TestInProcessAdaptersBindEveryRowOnDisk holds the in-process wiring to every row that
// diskAdapters binds in a map by command name, as it holds it to every field.
func TestInProcessAdaptersBindEveryRowOnDisk(t *testing.T) {
	m := &memory{}
	if err := m.Setup(); err != nil {
		t.Fatal(err)
	}
	for _, name := range analyzerNames {
		if _, bound := analyzerBindings(t, diskAdapters())[name]; !bound {
			t.Errorf("diskAdapters binds no checker for the row %s", name)
		}
	}
	disk, process := reflect.ValueOf(diskAdapters()), reflect.ValueOf(m.inProcessAdapters())
	for i := range disk.NumField() {
		if disk.Field(i).Kind() != reflect.Map {
			continue
		}
		for _, key := range disk.Field(i).MapKeys() {
			if !process.Field(i).MapIndex(key).IsValid() {
				t.Errorf("inProcessAdapters leaves %s of adapters.%s unbound: bind it there", key, disk.Type().Field(i).Name)
			}
		}
	}
}
