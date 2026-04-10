# 🚀 GitHub Release Notifier

A robust Go-based service that monitors GitHub repositories for new releases. Users can subscribe via email to receive real-time notifications whenever a new version of their favorite project is published.

🌍 **Live Demo:** [https://test-task-lb6xl.ondigitalocean.app/](https://test-task-lb6xl.ondigitalocean.app/)

## ✨ Key Features & Extras
This project was built with **Clean Architecture** principles and includes several production-grade enhancements:

* 🐳 **Full Dockerization**: Packaged with `Dockerfile` and `docker-compose` for seamless local development and deployment.
* 🎨 **Web Frontend**: A clean HTML/CSS interface for easy subscription management.
* ⚡ **High Performance with Redis**: Integrated **Redis/Valkey** caching for GitHub API responses to prevent rate limiting (10m TTL).
* 🔐 **Security**: Admin endpoints protected via **API Key Authentication** (`X-API-Key` header).
* 📊 **Observability**: **Prometheus** metrics exported at `/metrics` to monitor app health and subscription counts.
* 🔄 **CI/CD Pipeline**: Fully automated deployment to **DigitalOcean App Platform** on every `git push`.

## 🛠 Tech Stack
* **Language:** Go (Golang)
* **Database:** PostgreSQL (with `golang-migrate` for version control)
* **Caching:** Redis / Valkey
* **Infrastructure:** Docker, DigitalOcean
* **Protocols:** HTTP, SMTP for email delivery

## 🚀 Getting Started (Local Development)

1. **Clone the repository:**
   ```bash
   git clone [https://github.com/yan4e/github-release-notifier.git](https://github.com/yan4e/github-release-notifier.git)
   cd github-release-notifier
2. **Сonfiguration:**
   Create a .env file in the root directory and fill in your credentials:
    ```bash
   DATABASE_URL=postgres://user:pass@localhost:5432/db
    REDIS_URL=redis://localhost:6379
    SMTP_USER=your-email@gmail.com
    SMTP_PASS=your-app-password
    ADMIN_API_KEY=your-secure-key
3. **Run with Docker Compose:**
    ```bash
   docker-compose up --build
   ```
   The application will be available at http://localhost:8080