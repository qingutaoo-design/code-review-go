package repository

import (
	"time"

	"codemate-review/internal/model"

	"gorm.io/gorm"
)

// RepositoryRepo 仓库持久化
type RepositoryRepo struct {
	db *gorm.DB
}

func NewRepositoryRepo(db *gorm.DB) *RepositoryRepo {
	return &RepositoryRepo{db: db}
}

func (r *RepositoryRepo) FindByFullName(fullName string) (*model.RepositoryEntity, error) {
	var entity model.RepositoryEntity
	err := r.db.Where("full_name = ?", fullName).First(&entity).Error
	if err != nil {
		return nil, err
	}
	return &entity, nil
}

func (r *RepositoryRepo) Create(entity *model.RepositoryEntity) error {
	return r.db.Create(entity).Error
}

func (r *RepositoryRepo) UpdateIndexedAt(id int64) error {
	now := time.Now()
	return r.db.Model(&model.RepositoryEntity{}).Where("id = ?", id).Update("indexed_at", &now).Error
}

func (r *RepositoryRepo) FindOrCreate(fullName string, githubID int64, installID int64) (*model.RepositoryEntity, bool, error) {
	existing, err := r.FindByFullName(fullName)
	if err == nil {
		return existing, false, nil
	}
	entity := &model.RepositoryEntity{
		GithubID:       githubID,
		FullName:       fullName,
		InstallationID: installID,
		CreatedAt:      time.Now(),
	}
	if err := r.Create(entity); err != nil {
		return nil, false, err
	}
	return entity, true, nil
}
