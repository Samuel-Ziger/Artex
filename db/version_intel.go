package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type VersionTarget struct {
	ID           int64    `json:"id"`
	Type         string   `json:"type"`
	URL          string   `json:"url,omitempty"`
	Domain       string   `json:"domain,omitempty"`
	IP           string   `json:"ip,omitempty"`
	Port         int      `json:"port,omitempty"`
	ServiceName  string   `json:"service_name,omitempty"`
	Technologies []string `json:"technologies,omitempty"`
}

type VersionReconTask struct {
	ID          int64
	Description string
	Goal        string
}

type VersionObservation struct {
	ID                  int64             `json:"id"`
	TaskID              int64             `json:"task_id"`
	AssetID             int64             `json:"asset_id"`
	Product             string            `json:"product"`
	UpstreamVersion     string            `json:"upstream_version"`
	Distribution        string            `json:"distribution"`
	DistributionVersion string            `json:"distribution_version"`
	PackageName         string            `json:"package_name"`
	PackageRevision     string            `json:"package_revision"`
	Method              string            `json:"method"`
	Evidence            string            `json:"evidence"`
	Confidence          map[string]string `json:"confidence"`
	ObservedAt          time.Time         `json:"observed_at"`
	LastSeenAt          time.Time         `json:"last_seen_at"`
}

type CVESource struct {
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

type CVECandidate struct {
	ID                   int64       `json:"id"`
	ObservationID        int64       `json:"observation_id"`
	CVEID                string      `json:"cve_id"`
	Applicability        string      `json:"applicability"`
	AffectedVersions     string      `json:"affected_versions"`
	FixedVersions        string      `json:"fixed_versions"`
	Conditions           string      `json:"conditions"`
	ConditionsToCheck    []string    `json:"conditions_to_check"`
	Sources              []CVESource `json:"sources"`
	PublicPoCURL         string      `json:"public_poc_url"`
	KEV                  bool        `json:"kev"`
	Rationale            string      `json:"rationale"`
	CheckedAt            time.Time   `json:"checked_at"`
	HintNodeID           *int64      `json:"hint_node_id,omitempty"`
	VerificationIntentID *int64      `json:"verification_intent_id,omitempty"`
}

type VersionIntelligence struct {
	Observations []VersionObservation `json:"observations"`
	Candidates   []CVECandidate       `json:"candidates"`
}

func (d *DB) VersionTargets(taskID int64, limit int) ([]VersionTarget, error) {
	if limit < 1 || limit > 100 {
		limit = 30
	}
	rows, err := d.Query(`SELECT a.id,a.type,COALESCE(a.url,''),COALESCE(a.domain,''),COALESCE(a.ip,''),
COALESCE(a.port,0),COALESCE(a.service_name,''),array_to_json(a.technologies)::text
FROM assets a JOIN tasks t ON t.id=$1
WHERE t.deleted_at IS NULL AND NOT t.paused AND NOT t.queued AND t.status NOT IN ('done','failed','timeout')
  AND t.id=ANY(a.task_ids) AND a.type IN ('service','app')
  AND NOT EXISTS (SELECT 1 FROM version_recon_checks c WHERE c.task_id=t.id AND c.asset_id=a.id
                  AND c.checked_at > now()-interval '24 hours')
ORDER BY a.last_seen DESC,a.id DESC LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VersionTarget{}
	for rows.Next() {
		var target VersionTarget
		var technologies string
		if err := rows.Scan(&target.ID, &target.Type, &target.URL, &target.Domain, &target.IP,
			&target.Port, &target.ServiceName, &technologies); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(technologies), &target.Technologies); err != nil {
			return nil, err
		}
		out = append(out, target)
	}
	return out, rows.Err()
}

func (d *DB) PendingVersionReconTasks(limit int) ([]VersionReconTask, error) {
	if limit < 1 || limit > 20 {
		limit = 10
	}
	rows, err := d.Query(`SELECT DISTINCT t.id,t.description,t.goal FROM tasks t JOIN assets a ON t.id=ANY(a.task_ids)
WHERE t.deleted_at IS NULL AND NOT t.paused AND NOT t.queued AND t.status NOT IN ('done','failed','timeout')
AND a.type IN ('service','app')
AND NOT EXISTS (SELECT 1 FROM version_recon_checks c WHERE c.task_id=t.id AND c.asset_id=a.id
                AND c.checked_at > now()-interval '24 hours')
ORDER BY t.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VersionReconTask{}
	for rows.Next() {
		var task VersionReconTask
		if err := rows.Scan(&task.ID, &task.Description, &task.Goal); err != nil {
			return nil, err
		}
		out = append(out, task)
	}
	return out, rows.Err()
}

func (d *DB) versionAssetInTask(taskID, assetID int64) error {
	if taskID <= 0 || assetID <= 0 {
		return errors.New("tarefa e ativo são obrigatórios")
	}
	var ok bool
	err := d.QueryRow(`SELECT EXISTS(SELECT 1 FROM tasks t JOIN assets a ON a.id=$2
WHERE t.id=$1 AND t.deleted_at IS NULL AND NOT t.paused AND NOT t.queued AND t.status NOT IN ('done','failed','timeout')
AND t.id=ANY(a.task_ids))`, taskID, assetID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("ativo fora da tarefa ou tarefa pausada/encerrada")
	}
	return nil
}

func (d *DB) MarkVersionUnidentified(taskID, assetID int64, note string) error {
	if err := d.versionAssetInTask(taskID, assetID); err != nil {
		return err
	}
	if strings.TrimSpace(note) == "" {
		return errors.New("informe o que foi verificado")
	}
	_, err := d.Exec(`INSERT INTO version_recon_checks(task_id,asset_id,outcome,note)
VALUES($1,$2,'unidentified',$3) ON CONFLICT(task_id,asset_id) DO UPDATE
SET outcome='unidentified',note=EXCLUDED.note,checked_at=now()`, taskID, assetID, utf8Clean(note))
	return err
}

func versionFingerprint(o VersionObservation) string {
	parts := []string{o.Product, o.UpstreamVersion, o.Distribution, o.DistributionVersion,
		o.PackageName, o.PackageRevision, o.Method}
	for i := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(parts[i]))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return fmt.Sprintf("%x", sum)
}

func (d *DB) SaveVersionObservation(o VersionObservation) (id int64, created bool, err error) {
	if err = d.versionAssetInTask(o.TaskID, o.AssetID); err != nil {
		return
	}
	o.Product = strings.TrimSpace(o.Product)
	o.Method = strings.TrimSpace(o.Method)
	o.Evidence = strings.TrimSpace(o.Evidence)
	if o.Product == "" || o.Method == "" || o.Evidence == "" {
		err = errors.New("produto, método e evidência são obrigatórios")
		return
	}
	if o.Confidence == nil {
		o.Confidence = map[string]string{}
	}
	for field, confidence := range o.Confidence {
		if confidence != "observed" && confidence != "inferred" && confidence != "unknown" {
			err = fmt.Errorf("confiança inválida para %s", field)
			return
		}
	}
	if o.ObservedAt.IsZero() {
		o.ObservedAt = time.Now().UTC()
	}
	confidence, marshalErr := json.Marshal(o.Confidence)
	if marshalErr != nil {
		err = marshalErr
		return
	}
	tx, beginErr := d.Begin()
	if beginErr != nil {
		err = beginErr
		return
	}
	defer tx.Rollback()
	err = tx.QueryRow(`INSERT INTO version_observations
(task_id,asset_id,product,upstream_version,distribution,distribution_version,package_name,package_revision,
method,evidence,confidence,observed_at,fingerprint)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,$12,$13)
ON CONFLICT(task_id,asset_id,fingerprint) DO UPDATE SET
evidence=EXCLUDED.evidence,confidence=EXCLUDED.confidence,last_seen_at=now()
RETURNING id,(xmax=0)`, o.TaskID, o.AssetID, utf8Clean(o.Product), utf8Clean(o.UpstreamVersion),
		utf8Clean(o.Distribution), utf8Clean(o.DistributionVersion), utf8Clean(o.PackageName),
		utf8Clean(o.PackageRevision), utf8Clean(o.Method), utf8Clean(o.Evidence), string(confidence),
		o.ObservedAt, versionFingerprint(o)).Scan(&id, &created)
	if err != nil {
		return
	}
	_, err = tx.Exec(`INSERT INTO version_recon_checks(task_id,asset_id,outcome,note)
VALUES($1,$2,'observed','') ON CONFLICT(task_id,asset_id) DO UPDATE
SET outcome='observed',note='',checked_at=now()`, o.TaskID, o.AssetID)
	if err != nil {
		return
	}
	err = tx.Commit()
	return
}

func (d *DB) VersionObservationByID(id int64) (*VersionObservation, error) {
	var o VersionObservation
	var raw []byte
	err := d.QueryRow(`SELECT id,task_id,asset_id,product,upstream_version,distribution,distribution_version,
package_name,package_revision,method,evidence,confidence,observed_at,last_seen_at
FROM version_observations WHERE id=$1`, id).Scan(&o.ID, &o.TaskID, &o.AssetID, &o.Product,
		&o.UpstreamVersion, &o.Distribution, &o.DistributionVersion, &o.PackageName,
		&o.PackageRevision, &o.Method, &o.Evidence, &raw, &o.ObservedAt, &o.LastSeenAt)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &o.Confidence); err != nil {
		return nil, err
	}
	return &o, nil
}

func (d *DB) SaveCVECandidate(c CVECandidate) (id int64, created bool, err error) {
	obs, err := d.VersionObservationByID(c.ObservationID)
	if err != nil {
		return 0, false, err
	}
	if err := d.versionAssetInTask(obs.TaskID, obs.AssetID); err != nil {
		return 0, false, err
	}
	c.CVEID = strings.ToUpper(strings.TrimSpace(c.CVEID))
	if !validCVEID(c.CVEID) {
		return 0, false, errors.New("identificador CVE inválido")
	}
	if c.Applicability != "possible" && c.Applicability != "uncertain" && c.Applicability != "not_applicable" {
		return 0, false, errors.New("aplicabilidade inválida")
	}
	if strings.TrimSpace(c.Rationale) == "" || len(c.Sources) == 0 {
		return 0, false, errors.New("justificativa e fontes são obrigatórias")
	}
	for _, source := range c.Sources {
		if source.Kind == "" || !(strings.HasPrefix(source.URL, "https://") || strings.HasPrefix(source.URL, "http://")) {
			return 0, false, errors.New("cada fonte precisa de tipo e URL HTTP(S)")
		}
	}
	if c.CheckedAt.IsZero() {
		c.CheckedAt = time.Now().UTC()
	}
	sources, err := json.Marshal(c.Sources)
	if err != nil {
		return 0, false, err
	}
	err = d.QueryRow(`INSERT INTO cve_candidates
(observation_id,cve_id,applicability,affected_versions,fixed_versions,conditions,conditions_to_check,
sources,public_poc_url,kev,rationale,checked_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10,$11,$12)
ON CONFLICT(observation_id,cve_id) DO UPDATE SET
applicability=EXCLUDED.applicability,affected_versions=EXCLUDED.affected_versions,
fixed_versions=EXCLUDED.fixed_versions,conditions=EXCLUDED.conditions,
conditions_to_check=EXCLUDED.conditions_to_check,sources=EXCLUDED.sources,
public_poc_url=EXCLUDED.public_poc_url,kev=EXCLUDED.kev,rationale=EXCLUDED.rationale,
checked_at=EXCLUDED.checked_at
RETURNING id,(xmax=0)`, c.ObservationID, c.CVEID, c.Applicability, utf8Clean(c.AffectedVersions),
		utf8Clean(c.FixedVersions), utf8Clean(c.Conditions), c.ConditionsToCheck, string(sources),
		utf8Clean(c.PublicPoCURL), c.KEV, utf8Clean(c.Rationale), c.CheckedAt).Scan(&id, &created)
	return
}

func validCVEID(id string) bool {
	parts := strings.Split(id, "-")
	if len(parts) != 3 || parts[0] != "CVE" || len(parts[1]) != 4 || len(parts[2]) < 4 {
		return false
	}
	for _, part := range parts[1:] {
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func (d *DB) SetCVECandidateHint(id, nodeID int64) error {
	_, err := d.Exec(`UPDATE cve_candidates SET hint_node_id=$2 WHERE id=$1 AND hint_node_id IS NULL`, id, nodeID)
	return err
}

func (d *DB) CVECandidateHint(id int64) (int64, error) {
	var hint sql.NullInt64
	err := d.QueryRow(`SELECT hint_node_id FROM cve_candidates WHERE id=$1`, id).Scan(&hint)
	return hint.Int64, err
}

func (d *DB) ClearCVECandidateHint(id, nodeID int64) error {
	_, err := d.Exec(`UPDATE cve_candidates SET hint_node_id=NULL WHERE id=$1 AND hint_node_id=$2`, id, nodeID)
	return err
}

func (s *ExplorationStore) LinkCVECandidateIntent(candidateID, intentID int64) error {
	var valid bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM cve_candidates c
JOIN version_observations o ON o.id=c.observation_id JOIN tasks t ON t.id=o.task_id
JOIN exploration_nodes n ON n.id=$2 AND n.exploration_id=t.exploration_id AND n.kind='intent'
WHERE c.id=$1 AND t.exploration_id=$3)`, candidateID, intentID, s.expID).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return errors.New("CVE candidata e intenção precisam pertencer à mesma tarefa")
	}
	_, err = s.db.Exec(`UPDATE cve_candidates SET verification_intent_id=$2 WHERE id=$1`, candidateID, intentID)
	return err
}

func (s *ExplorationStore) CVECandidateAsset(candidateID int64) (int64, error) {
	var assetID int64
	err := s.db.QueryRow(`SELECT o.asset_id FROM cve_candidates c
JOIN version_observations o ON o.id=c.observation_id
JOIN tasks t ON t.id=o.task_id
WHERE c.id=$1 AND t.exploration_id=$2`, candidateID, s.expID).Scan(&assetID)
	if err == sql.ErrNoRows {
		return 0, errors.New("CVE candidata não pertence a esta tarefa")
	}
	return assetID, err
}

func (d *DB) VersionIntelligenceForAsset(taskID, assetID int64) (VersionIntelligence, error) {
	out := VersionIntelligence{Observations: []VersionObservation{}, Candidates: []CVECandidate{}}
	rows, err := d.Query(`SELECT id FROM version_observations WHERE task_id=$1 AND asset_id=$2
ORDER BY observed_at DESC,id DESC LIMIT 100`, taskID, assetID)
	if err != nil {
		return out, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, id := range ids {
		o, err := d.VersionObservationByID(id)
		if err != nil {
			return out, err
		}
		out.Observations = append(out.Observations, *o)
	}
	if len(ids) == 0 {
		return out, nil
	}
	cRows, err := d.Query(`SELECT c.id,c.observation_id,c.cve_id,c.applicability,c.affected_versions,
c.fixed_versions,c.conditions,array_to_json(c.conditions_to_check)::text,c.sources,c.public_poc_url,c.kev,c.rationale,
c.checked_at,c.hint_node_id,c.verification_intent_id FROM cve_candidates c
JOIN version_observations o ON o.id=c.observation_id
WHERE o.task_id=$1 AND o.asset_id=$2 ORDER BY c.checked_at DESC,c.id DESC LIMIT 300`, taskID, assetID)
	if err != nil {
		return out, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var c CVECandidate
		var sources []byte
		var conditions string
		var hint sql.NullInt64
		var intent sql.NullInt64
		if err := cRows.Scan(&c.ID, &c.ObservationID, &c.CVEID, &c.Applicability, &c.AffectedVersions,
			&c.FixedVersions, &c.Conditions, &conditions, &sources, &c.PublicPoCURL,
			&c.KEV, &c.Rationale, &c.CheckedAt, &hint, &intent); err != nil {
			return out, err
		}
		if err := json.Unmarshal(sources, &c.Sources); err != nil {
			return out, err
		}
		if err := json.Unmarshal([]byte(conditions), &c.ConditionsToCheck); err != nil {
			return out, err
		}
		if hint.Valid {
			c.HintNodeID = &hint.Int64
		}
		if intent.Valid {
			c.VerificationIntentID = &intent.Int64
		}
		out.Candidates = append(out.Candidates, c)
	}
	return out, cRows.Err()
}
