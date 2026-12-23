package main

// 1.303: the UDF registry.
//
// Tally lets a company put its own fields on a voucher - salesman, transport,
// destination, bori ka vajan. The names are the owner's, in his TDL, and they
// are not guessable: "VCHSalesmanName" here, "Salesman" in another company.
// So Munimji keeps a list of the names Tally itself has actually sent, and it
// never invents one. An entry that needs a field Tally has never sent is told
// so, and nothing is made up to fill the gap.
//
// The list is a small file in the app's own data folder, merged on every sync:
// a name that stops appearing is kept, with the date it was last seen, because
// an old voucher can still carry it.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const udfRegistryFile = "udf-registry.json"

type udfRegName struct {
	Name     string `json:"name"`  // exactly as Tally spelled it
	Count    int    `json:"count"` // how many vouchers carried it on the last sync that saw it
	FirstSee string `json:"first_seen"`
	LastSee  string `json:"last_seen"`
}

type udfRegistryFileT struct {
	Names []udfRegName `json:"names"`
	At    string       `json:"at,omitempty"`
	Note  string       `json:"note,omitempty"`
}

var udfRegMu sync.Mutex

func udfRegistryPath() string { return filepath.Join(privateDir(), udfRegistryFile) }

func loadUDFRegistry() udfRegistryFileT {
	udfRegMu.Lock()
	defer udfRegMu.Unlock()
	return loadUDFRegistryLocked()
}

func loadUDFRegistryLocked() udfRegistryFileT {
	var reg udfRegistryFileT
	raw, err := os.ReadFile(udfRegistryPath())
	if err == nil {
		json.Unmarshal(raw, &reg)
	}
	return reg
}

// udfRegistryMerge: fold what this sync saw into the list. Case is kept as
// Tally spells it; a name already on file is not duplicated by a different
// case, it is the same name.
func udfRegistryMerge(seen map[string]int, at string) error {
	udfRegMu.Lock()
	defer udfRegMu.Unlock()
	reg := loadUDFRegistryLocked()
	if at == "" {
		at = time.Now().Format("2006-01-02 15:04")
	}
	byKey := map[string]int{}
	for i, n := range reg.Names {
		byKey[strings.ToLower(n.Name)] = i
	}
	for name, count := range seen {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		k := strings.ToLower(name)
		if i, ok := byKey[k]; ok {
			reg.Names[i].Count = count
			reg.Names[i].LastSee = at
			continue
		}
		reg.Names = append(reg.Names, udfRegName{Name: name, Count: count, FirstSee: at, LastSee: at})
		byKey[k] = len(reg.Names) - 1
	}
	sort.Slice(reg.Names, func(i, j int) bool { return reg.Names[i].Name < reg.Names[j].Name })
	reg.At = at
	reg.Note = "Every name here came from Tally's own reply. Munimji sends a UDF name only if it is on this list."
	os.MkdirAll(privateDir(), 0755)
	b, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	tmp := udfRegistryPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, udfRegistryPath())
}

// udfRegistryMergeFromCensus: the names the last sync actually saw.
func udfRegistryMergeFromCensus() error {
	censusMu.Lock()
	seen := make(map[string]int, len(censusUDF))
	for n, c := range censusUDF {
		seen[n] = c
	}
	censusMu.Unlock()
	if len(seen) == 0 {
		return nil
	}
	return udfRegistryMerge(seen, "")
}

// udfRegistryKnown: lower-case name -> Tally's own spelling.
func udfRegistryKnown() map[string]string {
	reg := loadUDFRegistry()
	out := make(map[string]string, len(reg.Names))
	for _, n := range reg.Names {
		out[strings.ToLower(strings.TrimSpace(n.Name))] = n.Name
	}
	return out
}
