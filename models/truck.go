package models

type Truck struct {
	TruckID   string `json:"truckId"`
	DisplayID int    `json:"displayId"`
	PlateNo   string `json:"plateNo"`
	Status    string `json:"status"`
}
