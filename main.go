package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

const (
	addr        = ":8080"
	remoteAPI   = "https://www.kyureki.com/api/v1/game/game.php?id=%s"
	readTimeout = 10 * time.Second
)

var httpClient = &http.Client{
	Timeout: 8 * time.Second,
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", indexHandler)
	mux.HandleFunc("/game", gameProxyHandler)

	server := &http.Server{
		Addr:         addr,
		Handler:      logging(mux),
		ReadTimeout:  readTimeout,
		WriteTimeout: 15 * time.Second,
	}

	log.Printf("Server listening on %s", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("listen: %v", err)
	}
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, `<!doctype html>
<html lang="zh">
<head><meta charset="utf-8"><title>比赛查询</title></head>
<body>
<h3>输入比赛ID</h3>
<form method="get" action="/game">
  <input name="id" placeholder="比赛ID" required>
  <button type="submit">查询</button>
</form>
<p>或使用: /game?id=xxxx</p>
</body>
</html>`)
}

type apiRsp []TopItem

type TopItem struct {
	TaiKaiFull   string           `json:"taikai_full"`
	Status       string           `json:"status"`
	Date         string           `json:"date"`
	InningScores InningScoresItem `json:"inning_scores"`
}

type HalfInningItem struct {
	Inning string `json:"inning"`
	TeamID int    `json:"teamid"`
	Point  string `json:"point"`
}

type InningScoresItem struct {
	Team1    string             `json:"team1"`
	Team2    string             `json:"team2"`
	Team1Ten string             `json:"team1_ten"`
	Team2Ten string             `json:"team2_ten"`
	Score    [][]HalfInningItem `json:"score"`
}

func gameProxyHandler(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "缺少参数 id", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(remoteAPI, id), nil)
	if err != nil {
		http.Error(w, "创建请求失败", http.StatusInternalServerError)
		return
	}
	req.Header.Set("User-Agent", "GoProxy/1.0")

	resp, err := httpClient.Do(req)
	if err != nil {
		http.Error(w, "上游请求失败: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	var data apiRsp
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		log.Printf("decode response error: %v", err)
		http.Error(w, "解析响应失败", http.StatusInternalServerError)
		return
	}
	fmt.Fprintf(w, "%v %v %v\n", data[0].TaiKaiFull, data[0].Status, data[0].Date)
	fmt.Fprintf(w, "%-10s ", data[0].InningScores.Team1)
	for i := 0; i < len(data[0].InningScores.Score[0]); i++ {
		fmt.Fprintf(w, "%-3s ", data[0].InningScores.Score[0][i].Point)
	}
	fmt.Fprintf(w, "- %-3v\n", data[0].InningScores.Team1Ten)
	fmt.Fprintf(w, "%-10s ", data[0].InningScores.Team2)
	for i := 0; i < len(data[0].InningScores.Score[1]); i++ {
		fmt.Fprintf(w, "%-3s ", data[0].InningScores.Score[1][i].Point)
	}
	fmt.Fprintf(w, "- %-3v\n", data[0].InningScores.Team2Ten)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.String(), time.Since(start))
	})
}
