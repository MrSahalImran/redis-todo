package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	ctx = context.Background()
	rdb *redis.ClusterClient
	db  *gorm.DB
)

// ---------------- MODEL ----------------
type Todo struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	Title     string    `json:"title"`
	Completed bool      `json:"completed"`
	CreatedAt time.Time `json:"created_at"`
}

// ---------------- INIT DB ----------------
func initDB() {
	dsn := "host=database-1.ccho4aygk1j0.us-east-1.rds.amazonaws.com user=postgres password=YOUR_PASSWORD dbname=postgres port=5432 sslmode=disable"

	database, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("DB connection failed:", err)
	}

	database.AutoMigrate(&Todo{})
	db = database
}

// ---------------- INIT REDIS ----------------
func initRedis() {
	rdb = redis.NewClusterClient(&redis.ClusterOptions{
		Addrs: []string{
			"clustercfg.redistest.wcg4jw.use1.cache.amazonaws.com:6379",
		},
	})
}

// ---------------- HANDLERS ----------------

// Home Page (HTML)
func home(c *fiber.Ctx) error {
	var todos []Todo
	db.Find(&todos)

	html := "<h1>Todo App</h1>"
	html += `<form method="POST" action="/add">
		<input name="title" placeholder="Enter todo"/>
		<button type="submit">Add</button>
	</form><br/>`

	for _, t := range todos {
		html += fmt.Sprintf(`
			<div>
				<b>%s</b> [%v]
				<a href="/toggle/%d">Toggle</a>
				<a href="/delete/%d">Delete</a>
			</div>
		`, t.Title, t.Completed, t.ID, t.ID)
	}

	return c.SendString(html)
}

// CREATE
func addTodo(c *fiber.Ctx) error {
	title := c.FormValue("title")

	todo := Todo{Title: title}
	db.Create(&todo)

	// Invalidate cache
	rdb.Del(ctx, "todos")

	return c.Redirect("/")
}

// READ (API)
func getTodos(c *fiber.Ctx) error {
	// 1. Try cache
	val, err := rdb.Get(ctx, "todos").Result()
	if err == nil {
		return c.JSON(fiber.Map{
			"source": "cache",
			"data":   json.RawMessage(val),
		})
	}

	// 2. DB fallback
	var todos []Todo
	db.Find(&todos)

	jsonData, _ := json.Marshal(todos)

	// 3. Set cache
	rdb.Set(ctx, "todos", jsonData, time.Minute*5)

	return c.JSON(fiber.Map{
		"source": "db",
		"data":   todos,
	})
}

// UPDATE
func toggleTodo(c *fiber.Ctx) error {
	id := c.Params("id")

	var todo Todo
	db.First(&todo, id)

	todo.Completed = !todo.Completed
	db.Save(&todo)

	// Invalidate cache
	rdb.Del(ctx, "todos")

	return c.Redirect("/")
}

// DELETE
func deleteTodo(c *fiber.Ctx) error {
	id := c.Params("id")

	db.Delete(&Todo{}, id)

	// Invalidate cache
	rdb.Del(ctx, "todos")

	return c.Redirect("/")
}

// ---------------- MAIN ----------------
func main() {
	initDB()
	initRedis()

	app := fiber.New()

	app.Get("/", home)
	app.Post("/add", addTodo)
	app.Get("/todos", getTodos)
	app.Get("/toggle/:id", toggleTodo)
	app.Get("/delete/:id", deleteTodo)

	log.Println("Server running on :3000")
	app.Listen(":3000")
}
