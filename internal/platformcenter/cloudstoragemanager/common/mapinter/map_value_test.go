package mapinter

import (
	"fmt"
	"reflect"
	"testing"
)

func TestGetInt(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": 4.2, "e": "s"}

	if a, err := m.GetInt("a"); err != nil {
		t.Fatal(err)
	} else if a != 1 {
		t.Fatal("MapStrInter.GetInt(): a != 1")
	}

	if b, err := m.GetInt("b"); err != nil {
		t.Fatal(err)
	} else if b != 2 {
		t.Fatal("MapStrInter.GetInt(): b != 2")
	}

	if c, err := m.GetInt("c"); err != nil {
		t.Fatal(err)
	} else if c != 3 {
		t.Fatal("MapStrInter.GetInt(): c != 3.0")
	}

	if d, err := m.GetInt("d"); err != nil {
		t.Fatal(err)
	} else if d != 4 {
		t.Fatal("MapStrInter.GetInt(): d != 4")
	}

	if _, err := m.GetInt("e"); err == nil {
		t.Fatal(`MapStrInter.GetInt("e"): expected error`)
	}
}

func TestGetBool(t *testing.T) {
	m := MapStrInter{"a": true, "b": "1", "c": "0", "d": 2}

	if a, err := m.GetBool("a"); err != nil {
		t.Fatal(err)
	} else if !a {
		t.Fatal(`MapStrInter.GetBool("a"): expected true`)
	}

	if b, err := m.GetBool("b"); err != nil {
		t.Fatal(err)
	} else if !b {
		t.Fatal(`MapStrInter.GetBool("b"): expected true`)
	}

	if c, err := m.GetBool("c"); err != nil {
		t.Fatal(err)
	} else if c {
		t.Fatal(`MapStrInter.GetBool("c"): expected false`)
	}

	if _, err := m.GetBool("d"); err == nil {
		t.Fatal(`MapStrInter.GetBool("d"): expected error`)
	}
}

func TestGetBoolWithDefault(t *testing.T) {
	m := MapStrInter{"a": true, "b": "1", "c": "0", "d": 2}

	if !m.GetBoolWithDefault("a", false) {
		t.Fatal(`MapStrInter.GetBoolWithDefault("a", false) == false : expected true`)
	}

	if !m.GetBoolWithDefault("b", false) {
		t.Fatal(`MapStrInter.GetBoolWithDefault("b", false) == false : expected true`)
	}

	if m.GetBoolWithDefault("c", true) {
		t.Fatal(`MapStrInter.GetBoolWithDefault("c", true) == true : expected false`)
	}

	if !m.GetBoolWithDefault("d", true) {
		t.Fatal(`MapStrInter.GetBoolWithDefault("d", true) == false : expected true`)
	}
}

func TestGetInt64(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": 4.2, "e": "s"}

	if a, err := m.GetInt64("a"); err != nil {
		t.Fatal(err)
	} else if a != 1 {
		t.Fatal("MapStrInter.GetInt(): a != 1")
	}

	if b, err := m.GetInt64("b"); err != nil {
		t.Fatal(err)
	} else if b != 2 {
		t.Fatal("MapStrInter.GetInt(): b != 2")
	}

	if c, err := m.GetInt64("c"); err != nil {
		t.Fatal(err)
	} else if c != 3 {
		t.Fatal("MapStrInter.GetInt(): c != 3.0")
	}

	if d, err := m.GetInt64("d"); err != nil {
		t.Fatal(err)
	} else if d != 4 {
		t.Fatal("MapStrInter.GetInt(): d != 4")
	}

	if _, err := m.GetInt64("e"); err == nil {
		t.Fatal(`MapStrInter.GetInt("e"): expected error`)
	}
}

func TestGetFloat64(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 4.2, "d": "5.6", "e": "sx"}

	if a, err := m.GetFloat64("a"); err != nil {
		t.Fatal(err)
	} else if a != 1 {
		t.Fatal(`MapStrInter.GetFloat64("a"): a != 1`)
	}

	if b, err := m.GetFloat64("b"); err != nil {
		t.Fatal(err)
	} else if b != 2.0 {
		t.Fatal(`MapStrInter.GetFloat64("b"): b != 2.0`)
	}

	if c, err := m.GetFloat64("c"); err != nil {
		t.Fatal(err)
	} else if c != 4.2 {
		t.Fatal(`MapStrInter.GetFloat64("c"): c != 4.2`)
	}

	if d, err := m.GetFloat64("d"); err != nil {
		t.Fatal(err)
	} else if d != 5.6 {
		t.Fatal(`MapStrInter.GetFloat64("d"): d != 5.6`)
	}

	if _, err := m.GetFloat64("e"); err == nil {
		t.Fatal(`MapStrInter.GetFloat64("e"): expected error`)
	}
}

func TestGetStr(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": []byte{1, 23}}

	if _, err := m.GetStr("a"); err == nil {
		t.Fatal(`MapStrInter.GetStr("a"): expected error`)
	}

	if b, err := m.GetStr("b"); err != nil {
		t.Fatal(err)
	} else if b != "2" {
		t.Fatal(`MapStrInter.GetStr("b"): b != 2`)
	}

	if _, err := m.GetStr("c"); err == nil {
		t.Fatal(`MapStrInter.GetStr("c"): expected error`)
	}

	if _, err := m.GetStr("d"); err == nil {
		t.Fatal(`MapStrInter.GetStr("d"): expected error`)
	}
}

func TestGetIntWithDefault(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": 4.2, "e": "s"}

	if m.GetIntWithDefault("a", 100) != 1 {
		t.Fatal(`MapStrInter.GetIntWithDefault("a", 100) != 1`)
	}

	if m.GetIntWithDefault("b", 100) != 2 {
		t.Fatal(`MapStrInter.GetIntWithDefault("b", 100) != 2`)
	}

	if m.GetIntWithDefault("c", 100) != 3 {
		t.Fatal(`MapStrInter.GetIntWithDefault("c", 100) != 3`)
	}

	if m.GetIntWithDefault("d", 100) != 4 {
		t.Fatal(`MapStrInter.GetIntWithDefault("d", 100) != 4`)
	}

	if m.GetIntWithDefault("e", 100) != 100 {
		t.Fatal(`MapStrInter.GetIntWithDefault("e", 100) != 100`)
	}
}

func TestGetInt64WithDefault(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": 4.2, "e": "s"}

	if m.GetInt64WithDefault("a", 100) != 1 {
		t.Fatal(`MapStrInter.GetInt64WithDefault("a", 100) != 1`)
	}

	if m.GetInt64WithDefault("b", 100) != 2 {
		t.Fatal(`MapStrInter.GetInt64WithDefault("b", 100) != 2`)
	}

	if m.GetInt64WithDefault("c", 100) != 3 {
		t.Fatal(`MapStrInter.GetInt64WithDefault("c", 100) != 3`)
	}

	if m.GetInt64WithDefault("d", 100) != 4 {
		t.Fatal(`MapStrInter.GetInt64WithDefault("d", 100) != 4`)
	}

	if m.GetInt64WithDefault("e", 100) != 100 {
		t.Fatal(`MapStrInter.GetInt64WithDefault("e", 100) != 100`)
	}
}

func TestGetInt32WithDefault(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": 4.2, "e": "s"}

	if m.GetInt32WithDefault("a", 100) != 1 {
		t.Fatal(`MapStrInter.GetInt32WithDefault("a", 100) != 1`)
	}

	if m.GetInt32WithDefault("b", 100) != 2 {
		t.Fatal(`MapStrInter.GetInt32WithDefault("b", 100) != 2`)
	}

	if m.GetInt32WithDefault("c", 100) != 3 {
		t.Fatal(`MapStrInter.GetInt32WithDefault("c", 100) != 3`)
	}

	if m.GetInt32WithDefault("d", 100) != 4 {
		t.Fatal(`MapStrInter.GetInt32WithDefault("d", 100) != 4`)
	}

	if m.GetInt32WithDefault("e", 100) != 100 {
		t.Fatal(`MapStrInter.GetInt32WithDefault("e", 100) != 100`)
	}
}

func TestGetMapStrInter(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": "s"}
	m["e"] = MapStrInter{"1": 22}
	m["f"] = map[string]interface{}{"a": 1, "b": "2"}
	m["h"] = `{"status":"activated"}`

	if _, err := m.GetMapStrInter("a"); err == nil {
		t.Fatal(`GetMapStrInter("a"): expected error`)
	}

	if _, err := m.GetMapStrInter("b"); err == nil {
		t.Fatal(`GetMapStrInter("b"): expected error`)
	}

	if _, err := m.GetMapStrInter("c"); err == nil {
		t.Fatal(`GetMapStrInter("c"): expected error`)
	}

	if _, err := m.GetMapStrInter("d"); err == nil {
		t.Fatal(`GetMapStrInter("d"): expected error`)
	}

	if e, err := m.GetMapStrInter("e"); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(e, MapStrInter{"1": 22}) {
		fmt.Println(e)
		t.Fatalf(`GetMapStrInter("e"): expected map[string]interface{}{"1": 22}, get %v`, e)
	}

	if f, err := m.GetMapStrInter("f"); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(f, MapStrInter{"a": 1, "b": "2"}) {
		t.Fatalf(`GetMapStrInter("f"): expected map[string]interface{}{"a": 1, "b": "2"}, get: %v`, f)
	}

	if h, err := m.GetMapStrInter("h"); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(h, MapStrInter{"status": "activated"}) {
		t.Fatalf(`GetMapStrInter("f"): expected map[string]interface{}{"status": "activated"}, get %v`, h)
	}
}

func TestGetArray(t *testing.T) {
	m := MapStrInter{"a": 1, "b": []interface{}{1, 3}, "c": []interface{}{"a", "b"}, "d": []interface{}{'a', 'b'}}

	if _, err := m.GetArray("a"); err == nil {
		t.Fatal(`GetArray("a"): expected error`)
	}

	if b, err := m.GetArray("b"); err != nil {
		fmt.Println(reflect.TypeOf(m["b"]))
		t.Fatal(err)
	} else if !reflect.DeepEqual(b, []interface{}{1, 3}) {
		t.Fatalf(`m.GetArray("b"): expected []int{1, 3}, get %v`, b)
	}

	if c, err := m.GetArray("c"); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(c, []interface{}{"a", "b"}) {
		t.Fatalf(`m.GetArray("c"): expected []string{"a", "b"}, get %v`, c)
	}

	if d, err := m.GetArray("d"); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(d, []interface{}{'a', 'b'}) {
		t.Fatalf(`m.GetArray("d"): expected []byte{'a', 'b'}, get %v`, d)
	}
}

func TestSet(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": "s"}

	m.Set("a", 100)
	if m["a"] != 100 {
		t.Fatalf(`MapStrInter.Set("a", 100): expected 100, got %v`, m["a"])
	}
}

func TestDel(t *testing.T) {
	m := MapStrInter{"a": 1, "b": "2", "c": 3.0, "d": "s'"}

	m.Del("a")
	if m["a"] != nil {
		t.Fatalf(`MapStrInter.Del("a"): expected nil, got %v`, m["a"])
	}
}
