package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// 1.419: Cloud publish ab exe ko Pages repo me commit nahi karta (har exe
// ~15 MB, history 400 MB tak gayi thi). Exe GitHub Release "v<version>" ka
// asset banti hai, aur update.json usi ka download link padhta hai.
var (
	ghAPIBase    = "https://api.github.com"
	ghUploadBase = "https://uploads.github.com"
)

type ghRelease struct {
	ID     int64 `json:"id"`
	Assets []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"assets"`
}

func ghReq(method, u, token string, body io.Reader, ctype string, timeout time.Duration) (int, []byte, error) {
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Hisab-Sync")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("could not reach GitHub. Check the internet connection on this PC.")
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, rb, nil
}

// ghPutReleaseAsset: release tag ko dhoondo (na ho to branch par banao), same
// naam ki purani asset hatao, nayi upload karo. Lautata hai download link.
func ghPutReleaseAsset(token, owner, repo, branch, tag, name string, content []byte) (string, error) {
	if token == "" || owner == "" || repo == "" || tag == "" || name == "" || len(content) == 0 {
		return "", fmt.Errorf("release upload: token, owner, repo, tag, name and file are all needed")
	}
	base := ghAPIBase + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	code, rb, err := ghReq("GET", base+"/releases/tags/"+url.PathEscape(tag), token, nil, "", 45*time.Second)
	if err != nil {
		return "", err
	}
	var rel ghRelease
	switch code {
	case 200:
		if err := json.Unmarshal(rb, &rel); err != nil || rel.ID == 0 {
			return "", fmt.Errorf("release %s: GitHub sent an unreadable reply", tag)
		}
	case 404:
		jb, _ := json.Marshal(map[string]interface{}{
			"tag_name": tag, "target_commitish": branch, "name": tag,
		})
		code, rb, err = ghReq("POST", base+"/releases", token, bytes.NewReader(jb), "application/json", 45*time.Second)
		if err != nil {
			return "", err
		}
		if code != 201 {
			return "", fmt.Errorf("release %s: %s", tag, ghPlain(code, string(rb)))
		}
		if err := json.Unmarshal(rb, &rel); err != nil || rel.ID == 0 {
			return "", fmt.Errorf("release %s: GitHub sent an unreadable reply", tag)
		}
	default:
		return "", fmt.Errorf("release %s: %s", tag, ghPlain(code, string(rb)))
	}
	for _, a := range rel.Assets {
		if a.Name != name {
			continue
		}
		code, rb, err = ghReq("DELETE", fmt.Sprintf("%s/releases/assets/%d", base, a.ID), token, nil, "", 45*time.Second)
		if err != nil {
			return "", err
		}
		if code != 204 {
			return "", fmt.Errorf("old %s: %s", name, ghPlain(code, string(rb)))
		}
	}
	up := fmt.Sprintf("%s/repos/%s/%s/releases/%d/assets?name=%s", ghUploadBase,
		url.PathEscape(owner), url.PathEscape(repo), rel.ID, url.QueryEscape(name))
	code, rb, err = ghReq("POST", up, token, bytes.NewReader(content), "application/octet-stream", 5*time.Minute)
	if err != nil {
		return "", err
	}
	if code != 201 {
		return "", fmt.Errorf("%s: %s", name, ghPlain(code, string(rb)))
	}
	var asset struct {
		URL string `json:"browser_download_url"`
	}
	if err := json.Unmarshal(rb, &asset); err != nil || asset.URL == "" {
		return "", fmt.Errorf("%s: GitHub sent no download link", name)
	}
	return asset.URL, nil
}
