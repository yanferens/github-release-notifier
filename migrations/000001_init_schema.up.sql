CREATE TABLE repositories (
                              id SERIAL PRIMARY KEY,
                              full_name VARCHAR(255) UNIQUE NOT NULL,
                              last_seen_tag VARCHAR(255) DEFAULT '',
                              updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE subscriptions (
                               id SERIAL PRIMARY KEY,
                               email VARCHAR(255) NOT NULL,
                               repository_id INT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
                               token VARCHAR(255) UNIQUE NOT NULL,
                               is_confirmed BOOLEAN DEFAULT FALSE,
                               created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                               UNIQUE(email, repository_id) -- Один email не може підписатися на той самий репо двічі
);