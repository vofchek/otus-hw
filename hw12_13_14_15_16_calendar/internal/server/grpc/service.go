package internalgrpc

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/pb"
	"github.com/vofchek/otus-hw/hw12_13_14_15_calendar/internal/storage"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	App Application

	pb.UnimplementedEventsServiceServer
}

type Application interface {
	CreateEvent(
		ctx context.Context,
		userID int,
		title string,
		onDate time.Time,
		duration time.Duration,
		description string,
		notificateBefore time.Duration,
	) (storage.Event, error)

	UpdateEvent(
		ctx context.Context,
		userID int,
		id string,
		title string,
		onDate time.Time,
		duration time.Duration,
		description string,
		notificateBefore time.Duration,
	) (storage.Event, error)

	DeleteEvent(ctx context.Context, userID int, id string) error

	GetOnDate(ctx context.Context, userID int, date time.Time) ([]storage.Event, error)
	GetOnWeek(ctx context.Context, userID int, date time.Time) ([]storage.Event, error)
	GetOnMonth(ctx context.Context, userID int, date time.Time) ([]storage.Event, error)
}

func NewService(app Application) *Service {
	return &Service{
		App: app,
	}
}

func mapEventToEventMessage(e *storage.Event) *pb.Event {
	return &pb.Event{
		Id:               e.ID,
		Title:            e.Title,
		OnDate:           timestamppb.New(e.OnDate),
		Duration:         int64(e.Duration / time.Second),
		Description:      e.Description,
		UserId:           int64(e.UserID),
		NotificateBefore: int64(e.NotificateBefore / time.Second),
	}
}

func getUserID(ctx context.Context) (userID int, err error) {
	meta, _ := metadata.FromIncomingContext(ctx)
	rawUserIDs := meta.Get("user-id")
	if len(rawUserIDs) == 0 {
		userID, err = 0, errors.New("user undefined")
	} else {
		userID, err = strconv.Atoi(rawUserIDs[0])
	}

	return userID, err
}

func (s *Service) Create(ctx context.Context, req *pb.CreateRequest) (*pb.CreateResponse, error) {
	userID, err := getUserID(ctx)
	if err != nil {
		return nil, err
	}

	e, err := s.App.CreateEvent(
		ctx,
		userID,
		req.Title,
		req.OnDate.AsTime(),
		time.Duration(req.Duration*int64(time.Second)),
		req.Description,
		time.Duration(req.NotificateBefore*int64(time.Second)),
	)
	if err != nil {
		return nil, err
	}

	resp := &pb.CreateResponse{
		Data: mapEventToEventMessage(&e),
	}

	return resp, nil
}

func (s *Service) Update(ctx context.Context, req *pb.UpdateRequest) (*pb.UpdateResponse, error) {
	userID, err := getUserID(ctx)
	if err != nil {
		return nil, err
	}

	e, err := s.App.UpdateEvent(
		ctx,
		userID,
		req.Id,
		req.Title,
		req.OnDate.AsTime(),
		time.Duration(req.Duration)*time.Second,
		req.Description,
		time.Duration(req.NotificateBefore)*time.Second,
	)
	if err != nil {
		return nil, err
	}

	resp := &pb.UpdateResponse{
		Data: mapEventToEventMessage(&e),
	}

	return resp, nil
}

func (s *Service) Delete(ctx context.Context, req *pb.DeleteRequest) (resp *pb.DeleteResponse, err error) {
	userID, err := getUserID(ctx)
	if err != nil {
		return nil, err
	}

	err = s.App.DeleteEvent(ctx, userID, req.Id)
	if err != nil {
		return nil, err
	}

	resp = &pb.DeleteResponse{}
	return resp, nil
}

func (s *Service) GetOnDate(ctx context.Context, req *pb.GetOnDateRequest) (*pb.GetOnDateResponse, error) {
	userID, err := getUserID(ctx)
	if err != nil {
		return nil, err
	}

	resp := &pb.GetOnDateResponse{}
	events, err := s.App.GetOnDate(ctx, userID, req.Date.AsTime())
	if err != nil {
		return nil, err
	}

	resp.Data = make([]*pb.Event, len(events))
	for i, e := range events {
		resp.Data[i] = mapEventToEventMessage(&e)
	}

	return resp, nil
}

func (s *Service) GetOnWeek(ctx context.Context, req *pb.GetOnWeekRequest) (*pb.GetOnWeekResponse, error) {
	userID, err := getUserID(ctx)
	if err != nil {
		return nil, err
	}

	resp := &pb.GetOnWeekResponse{}
	events, err := s.App.GetOnWeek(ctx, userID, req.Date.AsTime())
	if err != nil {
		return nil, err
	}

	resp.Data = make([]*pb.Event, len(events))
	for i, e := range events {
		resp.Data[i] = mapEventToEventMessage(&e)
	}

	return resp, nil
}

func (s *Service) GetOnMonth(ctx context.Context, req *pb.GetOnMonthRequest) (*pb.GetOnMonthResponse, error) {
	userID, err := getUserID(ctx)
	if err != nil {
		return nil, err
	}

	resp := &pb.GetOnMonthResponse{}
	events, err := s.App.GetOnMonth(ctx, userID, req.Date.AsTime())
	if err != nil {
		return nil, err
	}

	resp.Data = make([]*pb.Event, len(events))
	for i, e := range events {
		resp.Data[i] = mapEventToEventMessage(&e)
	}

	return resp, nil
}
