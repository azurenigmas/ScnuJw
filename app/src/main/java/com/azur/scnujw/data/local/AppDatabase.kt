package com.azur.scnujw.data.local

import android.content.Context
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase

@Database(
    entities = [
        Course::class,
        Grade::class,
        Exam::class,
        MoodleCourse::class,
        Assignment::class,
        Announcement::class,
        Quiz::class,
        MoodleFile::class,
        AcademicOverview::class,
        CurriculumNode::class,
        CurriculumCourse::class,
        SecondClassGrade::class,
        JwxtMessage::class,
        FilteredCourse::class
    ],
    version = 6,
    exportSchema = false
)
abstract class AppDatabase : RoomDatabase() {
    abstract fun courseDao(): CourseDao
    abstract fun gradeDao(): GradeDao
    abstract fun examDao(): ExamDao
    abstract fun moodleDao(): MoodleDao
    abstract fun academicProgressDao(): AcademicProgressDao
    abstract fun secondClassGradeDao(): SecondClassGradeDao
    abstract fun jwxtMessageDao(): JwxtMessageDao
    abstract fun filteredCourseDao(): FilteredCourseDao

    companion object {
        private val gradeIds = object : Migration(3, 4) {
            override fun migrate(db: SupportSQLiteDatabase) {
                db.execSQL("ALTER TABLE grades ADD COLUMN jxbId TEXT NOT NULL DEFAULT ''")
                db.execSQL("ALTER TABLE grades ADD COLUMN xhId TEXT NOT NULL DEFAULT ''")
            }
        }

        private val filteredCourses = object : Migration(4, 5) {
            override fun migrate(db: SupportSQLiteDatabase) {
                db.execSQL(
                    """CREATE TABLE IF NOT EXISTS filtered_courses (
                        id TEXT NOT NULL PRIMARY KEY, name TEXT NOT NULL, code TEXT NOT NULL,
                        teacher TEXT NOT NULL, className TEXT NOT NULL, time TEXT NOT NULL,
                        place TEXT NOT NULL, mode TEXT NOT NULL, selectedAt TEXT NOT NULL,
                        seenAt INTEGER NOT NULL
                    )""".trimIndent()
                )
            }
        }

        private val assignmentAttachments = object : Migration(5, 6) {
            override fun migrate(db: SupportSQLiteDatabase) {
                db.execSQL("ALTER TABLE moodle_assignments ADD COLUMN attachmentsJson TEXT")
            }
        }

        fun build(context: Context): AppDatabase =
            Room.databaseBuilder(context, AppDatabase::class.java, "scnu_jw.db")
                .addMigrations(gradeIds, filteredCourses, assignmentAttachments)
                .fallbackToDestructiveMigration()
                .build()
    }
}
