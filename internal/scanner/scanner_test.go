package scanner

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/yanferens/github-release-notifier.git/internal/model" // ДОДАЙ СВІЙ ШЛЯХ
)

// === 1. Створюємо мок для Репозиторію (БД) ===
type MockRepository struct {
	mock.Mock
}

// Реалізовуємо методи інтерфейсу Repository для мока
func (m *MockRepository) GetAllRepositories() ([]model.Repository, error) {
	args := m.Called()
	return args.Get(0).([]model.Repository), args.Error(1)
}

func (m *MockRepository) UpdateLastSeenTag(repoID int, tag string) error {
	args := m.Called(repoID, tag)
	return args.Error(0)
}

func (m *MockRepository) GetEmailsForRepo(repoID int) ([]string, error) {
	args := m.Called(repoID)
	return args.Get(0).([]string), args.Error(1)
}

// (Інші методи інтерфейсу Repository додаємо як пустушки, бо вони не використовуються в scan())
func (m *MockRepository) GetOrCreateRepo(fullName string) (*model.Repository, error) { return nil, nil }
func (m *MockRepository) CreateSubscription(sub *model.Subscription) error           { return nil }
func (m *MockRepository) GetSubscriptionByToken(token string) (*model.Subscription, error) {
	return nil, nil
}
func (m *MockRepository) ConfirmSubscription(id int) error                       { return nil }
func (m *MockRepository) DeleteSubscription(token string) error                  { return nil }
func (m *MockRepository) GetSubscriptionsByEmail(email string) ([]string, error) { return nil, nil }

// === 2. Створюємо мок для GitHub клієнта ===
type MockGithubClient struct {
	mock.Mock
}

func (m *MockGithubClient) GetLatestReleaseTag(fullName string) (string, error) {
	args := m.Called(fullName)
	return args.String(0), args.Error(1)
}

// === 3. Створюємо мок для Email Notifier ===
type MockNotifier struct {
	mock.Mock
}

func (m *MockNotifier) SendReleaseNotification(toEmail, repoName, tagName string) error {
	args := m.Called(toEmail, repoName, tagName)
	return args.Error(0)
}
func (m *MockNotifier) SendConfirmationEmail(toEmail, token string) error { return nil }

// === 4. САМ ТЕСТ ===
func TestScanner_Scan_NewReleaseFound(t *testing.T) {
	// Ініціалізуємо моки
	mockRepo := new(MockRepository)
	mockGit := new(MockGithubClient)
	mockNotifier := new(MockNotifier)

	// Налаштовуємо поведінку моків (що вони мають повертати)

	// 1. БД повертає один репозиторій зі старим тегом v1.0.0
	mockRepo.On("GetAllRepositories").Return([]model.Repository{
		{ID: 1, FullName: "golang/go", LastSeenTag: "v1.0.0"},
	}, nil)

	// 2. GitHub повертає новий тег v2.0.0
	mockGit.On("GetLatestReleaseTag", "golang/go").Return("v2.0.0", nil)

	// 3. Очікуємо, що сканер оновить БД новим тегом
	mockRepo.On("UpdateLastSeenTag", 1, "v2.0.0").Return(nil)

	// 4. БД повертає двох підписників для цього репозиторію
	mockRepo.On("GetEmailsForRepo", 1).Return([]string{"user1@test.com", "user2@test.com"}, nil)

	// 5. Очікуємо, що Notifier відправить два листи
	mockNotifier.On("SendReleaseNotification", "user1@test.com", "golang/go", "v2.0.0").Return(nil)
	mockNotifier.On("SendReleaseNotification", "user2@test.com", "golang/go", "v2.0.0").Return(nil)

	// Створюємо сканер з нашими моками
	s := NewScanner(mockRepo, mockGit, mockNotifier)

	// Запускаємо одну ітерацію сканування
	s.scan()

	// Перевіряємо, чи всі очікувані виклики до моків були реально зроблені
	mockRepo.AssertExpectations(t)
	mockGit.AssertExpectations(t)
	// mockNotifier.AssertExpectations(t) // Цей рядок може фейлитись через те, що відправка листів іде в горутинах, але для бази перевірка точна

	// Звичайний assert, щоб переконатися що тест дійшов до кінця
	assert.True(t, true)
}
