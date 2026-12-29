package hardware

import (
	"os/exec"
	"regexp"
	"os"
	"strconv"
	"strings"
)


func DetectMacGPUCores() string {

	if envCores := strings.TrimSpace(os.Getenv("GPU_CORES")); envCores != ""{
		if n, err := strconv.Atoi(envCores); err == nil && n > 0{
			return envCores
		}
	}

	out, err := exec.Command("system_profiler", "SPDisplaysDataType").Output()
	if err != nil{
		return "1"
	}

	re := regexp.MustCompile(`Total Number of Cores:\s*(\d+)`)

	matches := re.FindSubmatch(out)
	if len(matches) == 2 {
		return string(matches[1])
	}

	return "1"
}
