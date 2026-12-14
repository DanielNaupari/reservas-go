// Reservas Peluquería: aplicación web para reservar citas en una peluquería ficticia.
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/DanielNaupari/reservas-go/internal/db"
	"github.com/DanielNaupari/reservas-go/internal/handlers"
	"github.com/DanielNaupari/reservas-go/internal/repository"
	"github.com/DanielNaupari/reservas-go/internal/service"
)

func main() {
	addr := flag.String("addr", ":8080", "dirección donde escucha el servidor")
	rutaDB := flag.String("db", "reservas.db", "ruta del fichero SQLite")
	flag.Parse()

	conexion, err := db.Abrir(*rutaDB)
	if err != nil {
		log.Fatal(err)
	}
	defer conexion.Close()

	repo := repository.Nuevo(conexion)
	reservas := service.NuevoReservaService(repo)

	h, err := handlers.Nuevo(repo, reservas, "templates")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.Handle("/", h.Rutas())

	log.Printf("Servidor en http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
