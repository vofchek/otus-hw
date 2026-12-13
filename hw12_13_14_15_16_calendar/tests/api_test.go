//go:build integration

package tests_test

import (
	"bytes"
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
)

const (
	jsonContentType = "application/json"
	userID          = 1
)

type apiResponse[T any] struct {
	Success bool   `json:"success"`
	Data    T      `json:"data"`
	Error   string `json:"error"`
}

var _ = Describe("test calendar http api server", func() {
	var apiUrl string

	apiUrl, exists := os.LookupEnv("CALENDAR_API_URL")

	if !exists {
		AbortSuite("CALENDAR_API_URL is not set")
	}

	title := "meeting"
	date := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

	var tr http.RoundTripper
	tr = &http.Transport{
		MaxIdleConns:    100,
		IdleConnTimeout: 90 * time.Second,
	}
	client := http.Client{
		Transport: tr,
	}

	var ID string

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

		ID = respObject.Data.ID
	})

	It("event date is busy", func() {
		req := internalhttp.CreateRequest{
			Title:            "date is busy",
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

		Expect(respObject.Error).ToNot(BeEmpty(), "api error is empty")
		Expect(resp.StatusCode).To(Equal(http.StatusInternalServerError))
	})

	It("get events on date", func() {
		req := internalhttp.GetRequest{
			Date: date,
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodGet,
			apiUrl+"/get-on-date",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while creating event, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[[]storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while creating answer object, %w", err)
		Expect(respObject.Error).To(BeEmpty(), "api error: %s", respObject.Error)

		Expect(resp.StatusCode).To(Equal(http.StatusOK), "status code is not 200")

		Expect(respObject.Success).To(BeTrue())
		Expect(respObject.Data).ToNot(BeEmpty())
		Expect(respObject.Data[0].ID).To(Equal(ID))
	})

	It("get events on week", func() {
		req := internalhttp.GetRequest{
			Date: date,
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodGet,
			apiUrl+"/get-on-week",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while searching events, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[[]storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while parsing answer object, %w", err)
		Expect(respObject.Error).To(BeEmpty(), "api error: %s", respObject.Error)

		Expect(resp.StatusCode).To(Equal(http.StatusOK), "status code is not 200")

		Expect(respObject.Success).To(BeTrue())
		Expect(respObject.Data).ToNot(BeEmpty())
		Expect(respObject.Data[0].ID).To(Equal(ID))
	})

	It("get events on month", func() {
		req := internalhttp.GetRequest{
			Date: date,
		}

		reqBody, err := json.Marshal(req)
		Expect(err).To(BeNil(), "error on marshaling request, %w", err)
		reqReader := bytes.NewReader(reqBody)

		httpReq, err := http.NewRequest(
			http.MethodGet,
			apiUrl+"/get-on-month",
			reqReader,
		)

		Expect(err).To(BeNil(), "error on creating request object, %w", err)

		httpReq.Header.Add("Content-type", jsonContentType)
		httpReq.Header.Add("X-User-ID", fmt.Sprintf("%d", userID))

		resp, err := client.Do(httpReq)

		Expect(err).To(BeNil(), "error while searching events, %w", err)

		respBody, err := io.ReadAll(resp.Body)
		Expect(err).To(BeNil(), "error while reading body, %w", err)

		var respObject apiResponse[[]storage.Event]
		err = json.Unmarshal(respBody, &respObject)
		Expect(err).To(BeNil(), "error while parsing answer object, %w", err)
		Expect(respObject.Error).To(BeEmpty(), "api error: %s", respObject.Error)

		Expect(resp.StatusCode).To(Equal(http.StatusOK), "status code is not 200")

		Expect(respObject.Success).To(BeTrue())
		Expect(respObject.Data).ToNot(BeEmpty())
		Expect(respObject.Data[0].ID).To(Equal(ID))
	})
})
