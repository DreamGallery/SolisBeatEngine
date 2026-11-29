// solis-live-service exposes the existing deterministic engines to a private
// server. The caller supplies a resolved, immutable MasterDB subset per match.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"solis-live-scoring/engine"
)

var supplements engine.SoloMasterTables

type request struct {
	Version int                     `json:"version"`
	Mode    string                  `json:"mode"`
	Seed    string                  `json:"seed"`
	Master  engine.SoloMasterTables `json:"master"`
	Input   json.RawMessage         `json:"input"`
}

func prepareMaster(m *engine.SoloMasterTables) {
	m.StrengthSt = make(map[int32]bool)
	m.WeaknessDownSt = make(map[int32]bool)
	m.WeaknessOtherSt = make(map[int32]bool)
	m.WeaknessSt = make(map[int32]bool)
	m.WeaknessEff = make(map[int32]bool)
	for _, v := range m.Setting.StatusEffectTypeStrengthList {
		m.StrengthSt[int32(v)] = true
	}
	for _, v := range m.Setting.StatusEffectTypeWeaknessDownList {
		m.WeaknessDownSt[int32(v)] = true
		m.WeaknessSt[int32(v)] = true
	}
	for _, v := range m.Setting.StatusEffectTypeWeaknessOtherList {
		m.WeaknessOtherSt[int32(v)] = true
		m.WeaknessSt[int32(v)] = true
	}
	for _, v := range m.Setting.SkillEfficacyTypeWeaknessDownList {
		m.WeaknessEff[int32(v)] = true
	}
	for _, v := range m.Setting.SkillEfficacyTypeWeaknessOtherList {
		m.WeaknessEff[int32(v)] = true
	}
}

func evaluate(r request) (any, error) {
	if r.Version != 1 {
		return nil, fmt.Errorf("unsupported bridge version")
	}
	seed, err := strconv.ParseInt(r.Seed, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("seed must be a signed int64 decimal string")
	}
	prepareMaster(&r.Master)
	r.Master.MusicBeatRateOverrides = supplements.MusicBeatRateOverrides
	r.Master.MusicBeatRateUnverified = supplements.MusicBeatRateUnverified
	r.Master.QuestCriticalThresholds = supplements.QuestCriticalThresholds
	var shape struct {
		Cards     []json.RawMessage          `json:"cards"`
		Decisions map[string]json.RawMessage `json:"decisions"`
	}
	if err := json.Unmarshal(r.Input, &shape); err != nil {
		return nil, err
	}
	if len(shape.Decisions) != 0 {
		return nil, fmt.Errorf("production matches cannot supply recorded decisions")
	}
	switch r.Mode {
	case "solo":
		if len(shape.Cards) != 5 {
			return nil, fmt.Errorf("solo needs five cards")
		}
		var in engine.SoloLiveInput
		if err := json.Unmarshal(r.Input, &in); err != nil {
			return nil, err
		}
		in.RNGSeed = seed
		return engine.EvaluateSoloLive(in, r.Master)
	case "battle":
		if len(shape.Cards) != 10 {
			return nil, fmt.Errorf("battle needs ten cards")
		}
		var in engine.BattleLiveInput
		if err := json.Unmarshal(r.Input, &in); err != nil {
			return nil, err
		}
		in.RNGSeed = seed
		return engine.SimulateBattleLive(in, r.Master)
	default:
		return nil, fmt.Errorf("unknown mode")
	}
}

func handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req request
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	if err := d.Decode(&req); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if err := d.Decode(new(any)); err != io.EOF {
		http.Error(w, "expected one JSON request", 400)
		return
	}
	result, err := evaluate(req)
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	if err := json.NewEncoder(w).Encode(map[string]any{"version": 1, "result": result}); err != nil {
		log.Print("response encoding failed")
	}
}

func main() {
	addr := flag.String("listen", "127.0.0.1:8091", "internal HTTP listen address")
	music := flag.String("music-supplement", "", "verified music coefficient supplement")
	critical := flag.String("critical-supplement", "", "quest critical threshold supplement")
	flag.Parse()
	if *music != "" {
		if err := engine.LoadMusicBeatRateSupplement(*music, &supplements); err != nil {
			log.Fatal(err)
		}
	}
	if *critical != "" {
		if err := engine.LoadQuestCriticalThresholdSupplement(*critical, &supplements); err != nil {
			log.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("POST /v1/live", handler)
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
