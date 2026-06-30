CREATE TABLE IF NOT EXISTS repositories (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    github_id BIGINT NOT NULL,
    full_name VARCHAR(255) NOT NULL UNIQUE,
    installation_id BIGINT NOT NULL DEFAULT 0,
    config JSON,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    indexed_at DATETIME(3) NULL,
    INDEX idx_full_name (full_name),
    INDEX idx_github_id (github_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS reviews (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    repo_id BIGINT NOT NULL,
    pr_number INT NOT NULL,
    commit_sha VARCHAR(64) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    overall_score INT NOT NULL DEFAULT 0,
    critical_count INT NOT NULL DEFAULT 0,
    high_count INT NOT NULL DEFAULT 0,
    medium_count INT NOT NULL DEFAULT 0,
    low_count INT NOT NULL DEFAULT 0,
    llm_tokens_used INT NOT NULL DEFAULT 0,
    llm_cost_usd DECIMAL(10,6) NOT NULL DEFAULT 0,
    duration_ms BIGINT NOT NULL DEFAULT 0,
    error_message TEXT,
    error_stage VARCHAR(50),
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    finished_at DATETIME(3) NULL,
    INDEX idx_repo_id (repo_id),
    INDEX idx_repo_pr (repo_id, pr_number),
    INDEX idx_status (status),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS review_comments (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    review_id BIGINT NOT NULL,
    agent_name VARCHAR(50) NOT NULL,
    severity INT NOT NULL DEFAULT 1,
    category VARCHAR(30) NOT NULL,
    file_path VARCHAR(500) NOT NULL,
    line INT NOT NULL DEFAULT 0,
    title VARCHAR(200) NOT NULL,
    description TEXT,
    suggestion TEXT,
    suggested_code TEXT,
    confidence INT NOT NULL DEFAULT 50,
    github_comment_id BIGINT NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX idx_review_id (review_id),
    INDEX idx_file_line (file_path(255), line)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
