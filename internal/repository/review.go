package repository

import (
	"time"

	"codemate-review/internal/model"

	"gorm.io/gorm"
)

// ReviewRepo 审查记录持久化
type ReviewRepo struct {
	db *gorm.DB
}

func NewReviewRepo(db *gorm.DB) *ReviewRepo {
	return &ReviewRepo{db: db}
}

func (r *ReviewRepo) Create(entity *model.ReviewEntity) error {
	return r.db.Create(entity).Error
}

func (r *ReviewRepo) UpdateStatus(id int64, status model.ReviewJobStatus, score int, critical, high, medium, low, tokens int, cost float64, durationMs int64, errMsg, errStage string) error {
	now := time.Now()
	updates := map[string]any{
		"status":        status,
		"overall_score": score,
		"critical_count": critical,
		"high_count":    high,
		"medium_count":  medium,
		"low_count":     low,
		"llm_tokens_used": tokens,
		"llm_cost_usd":  cost,
		"duration_ms":   durationMs,
		"finished_at":   &now,
	}
	if errMsg != "" {
		updates["error_message"] = errMsg
		updates["error_stage"] = errStage
	}
	return r.db.Model(&model.ReviewEntity{}).Where("id = ?", id).Updates(updates).Error
}

func (r *ReviewRepo) UpdateError(id int64, errStage, errMsg string) error {
	return r.db.Model(&model.ReviewEntity{}).Where("id = ?", id).Updates(map[string]any{
		"status":       model.JobStatusFailed,
		"error_stage":  errStage,
		"error_message": errMsg,
	}).Error
}

func (r *ReviewRepo) FindByID(id int64) (*model.ReviewEntity, error) {
	var entity model.ReviewEntity
	err := r.db.First(&entity, id).Error
	if err != nil {
		return nil, err
	}
	return &entity, nil
}

func (r *ReviewRepo) FindByRepoAndPR(repoID int64, prNumber int) ([]model.ReviewEntity, error) {
	var entities []model.ReviewEntity
	err := r.db.Where("repo_id = ? AND pr_number = ?", repoID, prNumber).
		Order("created_at DESC").Find(&entities).Error
	return entities, err
}
