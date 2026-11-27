package api

import (
	"log"
	"os"
	"speech-shadowing/internal"
	"speech-shadowing/internal/database"

	"github.com/gin-gonic/gin"
)

func StartServer(config *internal.Configuration, db *database.Db) {
	router := gin.Default()

	// logic
	router.POST("/api/do-exercise", doExercise(db, config))

	// exercises
	router.GET("/api/exercises", getExercises(db))
	router.POST("/api/exercises", postExercise(db))
	router.PUT("/api/exercises/:exercise_id", putExercise(db))
	router.DELETE("/api/exercises/:exercise_id", deleteExercise(db))

	// segments
	router.GET("/api/exercises/:exercise_id/segments", getSegments(db))
	router.POST("/api/exercises/:exercise_id/segments", postSegment(db))
	router.PUT("/api/exercises/:exercise_id/segments/:segment_id", putSegment(db))
	router.DELETE("/api/exercises/:exercise_id/segments/:segment_id", deleteSegment(db))

	router.POST("/api/bulk", postBulk(db))

	// serve frontend and static assets
	router.NoRoute(func(c *gin.Context) {
		filePath := config.StaticPath + c.Request.RequestURI
		if _, err := os.Stat(filePath); err == nil {
			c.File(filePath)
		} else {
			c.File(config.StaticPath + "/index.html")
		}
	})

	err := router.Run(config.Addr())
	if err != nil {
		log.Fatal(err)
	}
}
