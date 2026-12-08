package ytdlp

type Code string

const (
	CodeURLPlaylist          Code = "url_playlist"
	CodeURLEmpty             Code = "url_empty"
	CodeURLTooLong           Code = "url_too_long"
	CodeURLInvalidCharacters Code = "url_invalid_characters"
	CodeURLNotHTTP           Code = "url_not_http"
	CodeURLUserInfo          Code = "url_user_info"
	CodeMustBeOneOf          Code = "must_be_one_of"
	CodeAudioQualityRange    Code = "audio_quality_range"
	CodeAudioQualityFormat   Code = "audio_quality_format"
	CodeThumbnailUnsupported Code = "thumbnail_unsupported"
	CodeSubtitleLangsInvalid Code = "subtitle_langs_invalid"
	CodeCategoryUnknown      Code = "category_unknown"
	CodeCategoryRepeated     Code = "category_repeated"
	CodeCategoriesEmpty      Code = "categories_empty"
	CodeCookiesNotSent       Code = "cookies_not_sent"
	CodeCookiesNotEnabled    Code = "cookies_not_enabled"
	CodeSaveFolderMissing    Code = "save_folder_missing"
	CodeDeliveryMissing      Code = "delivery_missing"
	CodeCookiesTooLarge      Code = "cookies_too_large"
	CodeCookiesNotText       Code = "cookies_not_text"
	CodeCookiesEmpty         Code = "cookies_empty"
	CodeCookiesBadLine       Code = "cookies_bad_line"
	CodeCookiesInvalid       Code = "cookies_invalid"
	CodeInvalidFields        Code = "invalid_fields"
	CodeRequestNotObject     Code = "request_not_object"
	CodeRequestTooLarge      Code = "request_too_large"
	CodeRequestNotJSON       Code = "request_not_json"
	CodeCrossOrigin          Code = "cross_origin"
	CodeHostNotAllowed       Code = "host_not_allowed"
	CodeSignInRequired       Code = "sign_in_required"
	CodeNotReady             Code = "not_ready"
	CodeTooManyStreams       Code = "too_many_streams"
	CodeTooManyDownloads     Code = "too_many_downloads"
	CodeNoEndpoint           Code = "no_endpoint"
	CodeNoJob                Code = "no_job"
	CodeNoFile               Code = "no_file"
	CodeSavedFileMissing     Code = "saved_file_missing"
	CodeInternalError        Code = "internal_error"
	CodeUINotBuilt           Code = "ui_not_built"
	CodeNoSuchCheck          Code = "no_such_check"
	CodeUnknownField         Code = "unknown_field"
	CodeMustBeString         Code = "must_be_string"
	CodeMustBeBool           Code = "must_be_bool"
	CodeMustBeWhole          Code = "must_be_whole"
	CodeMustBeList           Code = "must_be_list"
	CodeMustBeObject         Code = "must_be_object"
	CodeQueueFull            Code = "queue_full"
	CodeTooManyJobs          Code = "too_many_jobs"
	CodeLowDisk              Code = "low_disk"
	CodeNotCancellable       Code = "not_cancellable"
	CodeNotDeletable         Code = "not_deletable"
	CodeInterruptedSaving    Code = "interrupted_saving"
	CodeInterruptedTooMany   Code = "interrupted_too_many"
	CodeCookiesLost          Code = "cookies_lost"
	CodeStoredInvalid        Code = "stored_invalid"
	CodeStorageFailed        Code = "storage_failed"
	CodeFileOutsideStage     Code = "file_outside_stage"
	CodeYtdlpFileMissing     Code = "ytdlp_file_missing"
	CodeYtdlpMultipleFiles   Code = "ytdlp_multiple_files"
	CodeYtdlpCouldntRun      Code = "ytdlp_couldnt_run"
	CodeYtdlpNoFile          Code = "ytdlp_no_file"
	CodeLiveSOCKS            Code = "live_socks"
	CodeTimedOut             Code = "timed_out"
	CodeStalled              Code = "stalled"
	CodeSaveShutdown         Code = "save_shutdown"
	CodeFileTooLarge         Code = "file_too_large"
	CodeYtdlpExitCode        Code = "ytdlp_exit_code"
	CodeYtdlpError           Code = "ytdlp_error"
)

var templates = map[Code]string{
	CodeURLPlaylist:          "Playlists and channels aren't supported yet. Paste a single video's URL.",
	CodeURLEmpty:             "Enter a video URL.",
	CodeURLTooLong:           "The URL is too long (at most {maxBytes} bytes).",
	CodeURLInvalidCharacters: "The URL contains invalid characters.",
	CodeURLNotHTTP:           "Enter a full http:// or https:// URL.",
	CodeURLUserInfo:          "Remove the user name and password from the URL.",
	CodeMustBeOneOf:          "Must be one of {values}.",
	CodeAudioQualityRange:    "Must be a whole number from 0 to 10.",
	CodeAudioQualityFormat:   "Only applies to mp3 and m4a.",
	CodeThumbnailUnsupported: "Can't embed a thumbnail in {container}.",
	CodeSubtitleLangsInvalid: "Use all, or up to 10 comma-separated language codes such as en or pt-BR.",
	CodeCategoryUnknown:      "Unknown category {category}.",
	CodeCategoryRepeated:     "Category {category} is listed twice.",
	CodeCategoriesEmpty:      "Pick at least one category.",
	CodeCookiesNotSent:       "No cookies were sent with this job.",
	CodeCookiesNotEnabled:    "Cookies were sent but useCookies is off.",
	CodeSaveFolderMissing:    "No save folder is configured for {kind}.",
	CodeDeliveryMissing:      "Turn on Save to server or Download to browser.",
	CodeCookiesTooLarge:      "Cookies must be at most 200 KiB.",
	CodeCookiesNotText:       "Cookies must be UTF-8 text without NUL bytes.",
	CodeCookiesEmpty:         "No cookies found. Export cookies.txt while signed in.",
	CodeCookiesBadLine:       "Line {line} isn't a cookies.txt entry. Export the file again in Netscape format.",
	CodeCookiesInvalid:       "These cookies aren't a valid cookies.txt file.",
	CodeInvalidFields:        "Some fields are invalid.",
	CodeRequestNotObject:     "Send the request as a JSON object.",
	CodeRequestTooLarge:      "The request is too large.",
	CodeRequestNotJSON:       "Send the request as application/json.",
	CodeCrossOrigin:          "Requests from other sites aren't allowed.",
	CodeHostNotAllowed:       "This host name isn't allowed. Check YTDLPARR_ALLOWED_HOSTS.",
	CodeSignInRequired:       "Sign in through your proxy to use yt-dlparr.",
	CodeNotReady:             "The server isn't ready. Try again in a few seconds.",
	CodeTooManyStreams:       "Too many event streams are open. Close another tab and try again.",
	CodeTooManyDownloads:     "Too many downloads are in progress. Try again when one has finished.",
	CodeNoEndpoint:           "There is no such API endpoint.",
	CodeNoJob:                "There is no such job. It may have expired.",
	CodeNoFile:               "There is no such file. Its job may have expired.",
	CodeSavedFileMissing:     "The saved file was moved or deleted.",
	CodeInternalError:        "Something went wrong on the server. Check its log.",
	CodeUINotBuilt:           "The web UI isn't built. Run just build.",
	CodeNoSuchCheck:          "No check has this name.",
	CodeUnknownField:         "Unknown field.",
	CodeMustBeString:         "Must be a string.",
	CodeMustBeBool:           "Must be true or false.",
	CodeMustBeWhole:          "Must be a whole number.",
	CodeMustBeList:           "Must be a list.",
	CodeMustBeObject:         "Must be an object.",
	CodeQueueFull:            "The queue is full. Try again when some downloads have finished.",
	CodeTooManyJobs:          "The server is holding too many active jobs. Try again when some have finished.",
	CodeLowDisk:              "The server is low on disk space. Free some space, then try again.",
	CodeNotCancellable:       "Only a queued or running job can be cancelled.",
	CodeNotDeletable:         "Only a finished job can be deleted. Cancel it first.",
	CodeInterruptedSaving:    "Interrupted while saving. Check the save folder.",
	CodeInterruptedTooMany:   "Interrupted too many times.",
	CodeCookiesLost:          "Cookies aren't kept across restarts. Retry from the browser.",
	CodeStoredInvalid:        "The saved job was invalid, so it didn't run. Retry from the browser.",
	CodeStorageFailed:        "Couldn't save the file. Check the server log for details.",
	CodeFileOutsideStage:     "The file landed outside its download folder and was deleted. Check the server's filename templates.",
	CodeYtdlpFileMissing:     "yt-dlp's file is missing.",
	CodeYtdlpMultipleFiles:   "yt-dlp reported more than one file.",
	CodeYtdlpCouldntRun:      "yt-dlp couldn't run.",
	CodeYtdlpNoFile:          "yt-dlp finished without a file.",
	CodeLiveSOCKS:            "Live streams can't go through a SOCKS proxy.",
	CodeTimedOut:             "The download timed out.",
	CodeStalled:              "The download stopped making progress.",
	CodeSaveShutdown:         "Shutdown interrupted saving the file. Retry the download.",
	CodeFileTooLarge:         "Nothing was downloaded. The file is probably larger than the server's limit ({limit}).",
	CodeYtdlpExitCode:        "yt-dlp exited with code {exitCode}.",
	CodeYtdlpError:           "yt-dlp reported an error.",
}
