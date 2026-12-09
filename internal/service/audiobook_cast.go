package service

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ============================================================
// 每本书的角色表：DATA_DIR/audiobook/<comic>/cast.json
//
// 男、女角色各自按「首次出场」的顺序编号，音色按编号在音色池中轮转，
// 因此前 len(池) 个同性别角色一定互不撞声（单纯按名字哈希时，两三个主角
// 就可能落到同一个音色上）。编号一旦分配就持久保存，同一角色跨章节音色不变。
// ============================================================

const (
	audiobookCastFileName   = "cast.json"
	audiobookCastVersion    = 1
	audiobookCastMaxPerRole = 2000
)

type audiobookCastFile struct {
	Version int      `json:"version"`
	Male    []string `json:"male"`
	Female  []string `json:"female"`
}

var audiobookCastMu sync.Mutex

func audiobookCastPath(comicID string) string {
	return filepath.Join(audiobookScriptsDir(), audiobookComicDirName(comicID), audiobookCastFileName)
}

// audiobookCastKey 与 SpeakerHash 相同的归一化：去空白、转小写。
func audiobookCastKey(speaker string) string {
	return strings.ToLower(strings.TrimSpace(speaker))
}

func loadAudiobookCast(comicID string) audiobookCastFile {
	var f audiobookCastFile
	data, err := os.ReadFile(audiobookCastPath(comicID))
	if err != nil || json.Unmarshal(data, &f) != nil {
		return audiobookCastFile{Version: audiobookCastVersion}
	}
	f.Male = dedupeTrimmed(f.Male)
	f.Female = dedupeTrimmed(f.Female)
	return f
}

func saveAudiobookCast(comicID string, f audiobookCastFile) error {
	f.Version = audiobookCastVersion
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	path := audiobookCastPath(comicID)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cast-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// assignAudiobookCast 为清单中有名字的男、女角色填写 CastIndex，新角色按出场顺序追加并保存。
// 保存失败时本次清单照常使用分配结果：同一章节在空表上的分配是确定的，清单与逐段音频
// 接口仍会得到相同的音色和 audioKey。
func assignAudiobookCast(comicID string, segments []AudiobookManifestSegment) {
	audiobookCastMu.Lock()
	defer audiobookCastMu.Unlock()

	cast := loadAudiobookCast(comicID)
	index := map[string]map[string]int{VoiceRoleMale: {}, VoiceRoleFemale: {}}
	for i, key := range cast.Male {
		index[VoiceRoleMale][key] = i
	}
	for i, key := range cast.Female {
		index[VoiceRoleFemale][key] = i
	}
	changed := false
	for i := range segments {
		seg := &segments[i]
		key := audiobookCastKey(seg.Speaker)
		role := AudiobookVoiceRole(seg.Type, seg.Gender)
		// 同一角色在后续分段或章节里若 AI 标成 unknown，沿用角色表中已确认的性别，避免突然退回旁白。
		if seg.Type == "dialogue" && role == VoiceRoleNarrator && key != "" {
			_, isMale := index[VoiceRoleMale][key]
			_, isFemale := index[VoiceRoleFemale][key]
			if isMale && !isFemale {
				seg.Gender = "male"
				role = VoiceRoleMale
			} else if isFemale && !isMale {
				seg.Gender = "female"
				role = VoiceRoleFemale
			}
		}
		if (role != VoiceRoleMale && role != VoiceRoleFemale) || key == "" {
			continue
		}
		n, ok := index[role][key]
		if !ok {
			list := &cast.Male
			if role == VoiceRoleFemale {
				list = &cast.Female
			}
			if len(*list) >= audiobookCastMaxPerRole {
				continue // 极端情况下回落到按名字哈希
			}
			n = len(*list)
			*list = append(*list, key)
			index[role][key] = n
			changed = true
		}
		seg.CastIndex = &n
	}
	if changed {
		if err := saveAudiobookCast(comicID, cast); err != nil {
			log.Printf("[audiobook] 保存角色表失败 %s: %v", comicID, err)
		}
	}
}
