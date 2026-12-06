package router

import "github.com/gofiber/fiber/v3"

type response struct {
	Data  *probeStatus `json:"data,omitempty"`
	Error *problem     `json:"error,omitempty"`
}

type probeStatus struct {
	Status string `json:"status"`
}

type problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeStatus(c fiber.Ctx, state string) error {
	c.Set(fiber.HeaderCacheControl, "no-store")

	return c.JSON(response{Data: &probeStatus{Status: state}}, fiber.MIMEApplicationJSON)
}

func writeError(c fiber.Ctx, status int, code, message string) error {
	c.Set(fiber.HeaderCacheControl, "no-store")

	return c.Status(status).JSON(response{Error: &problem{Code: code, Message: message}}, fiber.MIMEApplicationJSON)
}
