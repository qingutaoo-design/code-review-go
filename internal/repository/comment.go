package repository

import (
	"time"

	"codemate-review/internal/model"

	"gorm.io/gorm"
)

// CommentRepo 审查评论持久化
type CommentRepo struct {
	db *gorm.DB
}

func NewCommentRepo(db *gorm.DB) *CommentRepo {
	return &CommentRepo{db: db}
}

func (r *CommentRepo) BatchCreate(comments []model.ReviewCommentEntity) error {
	if len(comments) == 0 {
		return nil
	}
	now := time.Now()
	for i := range comments {
		comments[i].CreatedAt = now
	}
	return r.db.CreateInBatches(comments, 100).Error
}

func (r *CommentRepo) FindByReviewID(reviewID int64) ([]model.ReviewCommentEntity, error) {
	var entities []model.ReviewCommentEntity
	err := r.db.Where("review_id = ?", reviewID).Order("created_at ASC").Find(&entities).Error
	return entities, err
}
