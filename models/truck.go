package models

type Truck struct {
	TruckID    string `json:"truckId"`
	DisplayID  int    `json:"displayId"`
	CustomName string `json:"customName"`
	PlateNo    string `json:"plateNo"`
	Status     string `json:"status"`
}
