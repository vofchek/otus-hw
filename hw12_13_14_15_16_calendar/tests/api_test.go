//go:build integration

package tests_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	internalhttp "github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/server/http"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
	sqlstorage "github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage/sql"
)

const (
	jsonContentType = "application/json"
	userID          = 1
	anotherUserId   = 2 // пользователь из seeds/00001_create_user.sql
)

type apiResponse[T any] struct {
	Success bool   `json:"success"`
	Data    T      `json:"data"`
	Error   string `json:"error"`
}

func newTestStorage() *sqlstorage.Storage {
	calendarDSN, exists := os.LookupEnv("TEST_CALENDAR_DSN")
	Expect(exists).To(BeTrue(), "TEST_CALENDAR_DSN is not set")

	st := sqlstorage.New(calendarDSN)
	Expect(st.Connect(context.Background())).To(BeNil(), "cant connect to db")
	DeferCleanup(func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		Expect(st.Close(closeCtx)).To(BeNil(), "error on db close")
	})

	return st
}

// addTestEvent добавляет событие напрямую в БД и удаляет его после теста.
func addTestEvent(st *sqlstorage.Storage, event storage.Event) storage.Event {
	if event.ID == "" {
		event.ID = storage.NewEvent().ID
	}
	Expect(st.Add(context.Background(), event)).To(BeNil(), "error on adding test event")

	DeferCleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = st.Delete(cleanupCtx, event.ID)
	})

	return event
}

func createClient() *http.Client {
	var tr http.RoundTripper
	tr = &http.Transport{
		MaxIdleConns:    100,
		IdleConnTimeout: 90 * time.Second,
	}
	client := &http.Client{
		Transport: tr,
	}

	return client
}

var _ = Describe("test calendar http api server", func() {
	var apiUrl string

	apiUrl, exists := os.LookupEnv("CALENDAR_API_URL")

	if !exists {
		AbortSuite("CALENDAR_API_URL is not set")
	}

	title := "meeting"
	date := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	client := createClient()
	var realStorage *sqlstorage.Storage

	BeforeEach(func() {
		realStorage = newTestStorage()
	})

	It("can create event", func() {
		req := internalhttp.CreateRequest{
			Title:            title,
			OnDate:           date,
			Duration:         int64(time.Hour / time.Second),
			Description:      "discuss plans",
			NotificateBefore: int64(time.Hour / time.Second),
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodPost,
			apiUrl+"/create",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)
		Expect(respObject.Error).To(BeEmpty(), "api error: %s", respObject.Error)

		Expect(resp.StatusCode).To(Equal(http.StatusOK), "status code is not 200")

		Expect(respObject.Success).To(BeTrue())
		Expect(respObject.Data.ID).ToNot(BeEmpty())
		Expect(respObject.Data.Title).To(Equal(title))
		Expect(respObject.Data.OnDate.Equal(date)).To(BeTrue())

		DeferCleanup(func() {
			_ = realStorage.Delete(context.Background(), respObject.Data.ID)
		})
	})

	It("can update event", func() {
		event := addTestEvent(realStorage, storage.Event{
			Title:    title,
			OnDate:   date,
			Duration: time.Hour,
			UserID:   userID,
		})

		newEventData := internalhttp.CreateRequest{
			Title:            "new title",
			OnDate:           time.Date(2090, 1, 1, 0, 0, 0, 0, time.UTC),
			Duration:         int64(time.Hour / time.Second),
			Description:      "discuss plans",
			NotificateBefore: int64(time.Hour / time.Second),
		}

		req := internalhttp.UpdateRequest{
			ID:            event.ID,
			CreateRequest: newEventData,
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodPost,
			apiUrl+"/update",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)
		Expect(respObject.Error).To(BeEmpty(), "api error: %s", respObject.Error)

		Expect(resp.StatusCode).To(Equal(http.StatusOK), "status code is not 200")

		Expect(respObject.Success).To(BeTrue())
		Expect(respObject.Data.ID).ToNot(BeEmpty())
		Expect(respObject.Data.Title).To(Equal(newEventData.Title))
		Expect(respObject.Data.OnDate.Equal(newEventData.OnDate)).To(BeTrue())
	})

	It("can delete event", func() {
		event := addTestEvent(realStorage, storage.Event{
			Title:    title,
			OnDate:   date,
			Duration: time.Hour,
			UserID:   userID,
		})

		req := internalhttp.DeleteRequest{
			ID: event.ID,
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodPost,
			apiUrl+"/delete",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)
		Expect(respObject.Error).To(BeEmpty(), "api error: %s", respObject.Error)

		Expect(resp.StatusCode).To(Equal(http.StatusOK), "status code is not 200")
		Expect(respObject.Success).To(BeTrue())

		_, err = realStorage.GetByID(context.Background(), event.ID)
		Expect(err).To(MatchError(storage.ErrNotFound))
	})

})

var _ = Describe("testing errors", func() {
	var apiUrl string

	apiUrl, exists := os.LookupEnv("CALENDAR_API_URL")

	if !exists {
		AbortSuite("CALENDAR_API_URL is not set")
	}

	title := "meeting"
	date := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	client := createClient()
	var realStorage *sqlstorage.Storage
	defaultEventData := internalhttp.CreateRequest{
		Title:            "date is busy",
		OnDate:           date,
		Duration:         int64(time.Hour / time.Second),
		Description:      "discuss plans",
		NotificateBefore: int64(time.Hour / time.Second),
	}

	BeforeEach(func() {
		realStorage = newTestStorage()
	})

	It("user must be logged in", func() {
		// Отправляем валидные данные, чтобы запрос отклонялся именно из-за отсутствия пользователя.
		reqBody, err := json.Marshal(defaultEventData)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)

		httpReq, err := http.NewRequest(http.MethodPost, apiUrl+"/create", bytes.NewReader(reqBody))
		Expect(err).To(BeNil(), "error on creating request object, %w", err)
		httpReq.Header.Add("Content-type", jsonContentType)
		// Заголовок X-User-ID намеренно не передаём.

		resp, err := client.Do(httpReq)
		Expect(err).To(BeNil(), "error while creating event, %w", err)
		DeferCleanup(func() { _ = resp.Body.Close() })

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)

		Expect(resp.StatusCode).To(Equal(http.StatusUnauthorized))
		Expect(respObject.Success).To(BeFalse())
		Expect(respObject.Error).To(ContainSubstring(internalhttp.ErrUnkonwnUser.Error()))

		events, err := realStorage.GetByPeriod(context.Background(), userID, date, date.Add(time.Hour))
		Expect(err).To(BeNil(), "error on checking events in db")
		Expect(events).To(BeEmpty(), "event must not be created without X-User-ID")
	})

	It("event date is required", func() {
		req := internalhttp.CreateRequest{
			Title:            "date is busy",
			Duration:         int64(time.Hour / time.Second),
			Description:      "discuss plans",
			NotificateBefore: int64(time.Hour / time.Second),
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodPost,
			apiUrl+"/create",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)

		Expect(respObject.Error).To(ContainSubstring(storage.ErrOnDateRequired.Error()))
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
	})

	It("event duration is required", func() {
		req := internalhttp.CreateRequest{
			Title:            "date is busy",
			OnDate:           time.Now(),
			Description:      "discuss plans",
			NotificateBefore: int64(time.Hour / time.Second),
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodPost,
			apiUrl+"/create",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)

		Expect(respObject.Error).To(ContainSubstring(storage.ErrDurationRequired.Error()))
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
	})

	It("event date is busy", func() {
		addTestEvent(realStorage, storage.Event{
			Title:    title,
			OnDate:   date,
			Duration: time.Hour,
			UserID:   userID,
		})

		req := defaultEventData

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodPost,
			apiUrl+"/create",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)

		Expect(respObject.Error).To(ContainSubstring(storage.ErrDateBusy.Error()))
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
	})

	It("update event of another user is forbidden", func() {
		event := addTestEvent(realStorage, storage.Event{
			Title:    title,
			OnDate:   date,
			Duration: time.Hour,
			UserID:   userID,
		})

		req := internalhttp.UpdateRequest{
			ID:            event.ID,
			CreateRequest: defaultEventData,
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodPost,
			apiUrl+"/update",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", anotherUserId))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)

		Expect(resp.StatusCode).To(Equal(http.StatusForbidden))
	})

	It("delete event of another user is forbidden", func() {
		event := addTestEvent(realStorage, storage.Event{
			Title:    title,
			OnDate:   date,
			Duration: time.Hour,
			UserID:   userID,
		})

		req := internalhttp.DeleteRequest{
			ID: event.ID,
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodPost,
			apiUrl+"/delete",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", anotherUserId))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)

		Expect(resp.StatusCode).To(Equal(http.StatusForbidden))
	})
})

var _ = Describe("testing events search", func() {
	var apiUrl string

	apiUrl, exists := os.LookupEnv("CALENDAR_API_URL")

	if !exists {
		AbortSuite("CALENDAR_API_URL is not set")
	}

	// Среда, 2 января 2030 (неделя: 31 декабря — 7 января).
	date := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	client := createClient()
	var realStorage *sqlstorage.Storage

	var onDay, onDayLater, onWeek, onMonth, otherWeekInMonth, otherMonth storage.Event

	searchEvents := func(path string) []storage.Event {
		reqBody, err := json.Marshal(internalhttp.GetRequest{Date: date})
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)

		httpReq, err := http.NewRequest(http.MethodGet, apiUrl+path, bytes.NewReader(reqBody))
		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)
		Expect(err).To(BeNil(), "error while searching events, %w", err)
		DeferCleanup(func() { _ = resp.Body.Close() })

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[[]storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while parsing answer object, %w", err)
		Expect(respObject.Error).To(BeEmpty(), "api error: %s", respObject.Error)
		Expect(resp.StatusCode).To(Equal(http.StatusOK), "status code is not 200")
		Expect(respObject.Success).To(BeTrue())

		for _, e := range respObject.Data {
			Expect(e.UserID).To(Equal(userID), "events of another user must be ignored")
		}

		return respObject.Data
	}

	addEvent := func(userID int, onDate time.Time) storage.Event {
		return addTestEvent(realStorage, storage.Event{
			Title:    "meeting",
			OnDate:   onDate,
			Duration: time.Hour,
			UserID:   userID,
		})
	}

	BeforeEach(func() {
		realStorage = newTestStorage()

		// События текущего пользователя в разных временных рамках.
		onDay = addEvent(userID, time.Date(2030, 1, 2, 10, 0, 0, 0, time.UTC))
		onDayLater = addEvent(userID, time.Date(2030, 1, 2, 15, 0, 0, 0, time.UTC))
		onWeek = addEvent(userID, time.Date(2030, 1, 4, 10, 0, 0, 0, time.UTC))
		onMonth = addEvent(userID, time.Date(2030, 1, 20, 10, 0, 0, 0, time.UTC))
		otherWeekInMonth = addEvent(userID, time.Date(2030, 1, 28, 10, 0, 0, 0, time.UTC))
		otherMonth = addEvent(userID, time.Date(2030, 2, 1, 10, 0, 0, 0, time.UTC))

		// События другого пользователя в тех же день, неделю и месяц.
		addEvent(anotherUserId, time.Date(2030, 1, 2, 11, 0, 0, 0, time.UTC))
		addEvent(anotherUserId, time.Date(2030, 1, 5, 11, 0, 0, 0, time.UTC))
		addEvent(anotherUserId, time.Date(2030, 1, 15, 11, 0, 0, 0, time.UTC))
	})

	It("get events on date", func() {
		events := searchEvents("/get-on-date")
		Expect(events).To(HaveLen(2))
		Expect(events[0].ID).To(Equal(onDay.ID))
		Expect(events[1].ID).To(Equal(onDayLater.ID))
	})

	It("get events on week", func() {
		events := searchEvents("/get-on-week")
		Expect(events).To(HaveLen(3))
		Expect(events[0].ID).To(Equal(onDay.ID))
		Expect(events[1].ID).To(Equal(onDayLater.ID))
		Expect(events[2].ID).To(Equal(onWeek.ID))
	})

	It("get events on month", func() {
		events := searchEvents("/get-on-month")
		Expect(events).To(HaveLen(5))
		Expect(events[0].ID).To(Equal(onDay.ID))
		Expect(events[1].ID).To(Equal(onDayLater.ID))
		Expect(events[2].ID).To(Equal(onWeek.ID))
		Expect(events[3].ID).To(Equal(onMonth.ID))
		Expect(events[4].ID).To(Equal(otherWeekInMonth.ID))
		Expect(events).ToNot(ContainElement(HaveField("ID", Equal(otherMonth.ID))))
	})
})
