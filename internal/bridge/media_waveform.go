package bridge

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
)

// convertVoiceAndGetWaveform конвертирует аудиофайл в Ogg Opus и рассчитывает
// массив из 64 нормализованных амплитуд (0..1024) и точную длительность в миллисекундах
// для нативных голосовых сообщений Element X (спецификация MSC3245 / MSC1767).
func convertVoiceAndGetWaveform(audioData []byte) (oggData []byte, waveform []int, durationMs int, err error) {
	if len(audioData) == 0 {
		return nil, nil, 0, fmt.Errorf("empty audio data")
	}

	tmpInput, err := os.CreateTemp("", "voice-in-*")
	if err != nil {
		return nil, nil, 0, fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpInputPath := tmpInput.Name()
	defer os.Remove(tmpInputPath)

	if _, err := tmpInput.Write(audioData); err != nil {
		tmpInput.Close()
		return nil, nil, 0, fmt.Errorf("failed to write audio data: %w", err)
	}
	tmpInput.Close()

	// 1. Декодируем в 1-канальный 8 кГц PCM s16le для расчета волновой формы и длительности
	pcmCmd := exec.Command("ffmpeg",
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-i", tmpInputPath,
		"-ac", "1",
		"-ar", "8000",
		"-f", "s16le",
		"-",
	)

	var pcmBuf bytes.Buffer
	var pcmErrBuf bytes.Buffer
	pcmCmd.Stdout = &pcmBuf
	pcmCmd.Stderr = &pcmErrBuf

	if err := pcmCmd.Run(); err != nil {
		return nil, nil, 0, fmt.Errorf("ffmpeg pcm extraction failed: %w, stderr: %s", err, pcmErrBuf.String())
	}

	pcmBytes := pcmBuf.Bytes()
	numSamples := len(pcmBytes) / 2
	if numSamples == 0 {
		return nil, nil, 0, fmt.Errorf("no PCM audio samples decoded")
	}

	// Точная длительность в миллисекундах: sample_count * 1000 / 8000
	durationMs = (numSamples * 1000) / 8000
	if durationMs == 0 {
		durationMs = 1000
	}

	// Читаем int16 сэмплы
	samples := make([]int16, numSamples)
	reader := bytes.NewReader(pcmBytes)
	if err := binary.Read(reader, binary.LittleEndian, &samples); err != nil {
		return nil, nil, durationMs, fmt.Errorf("failed to parse PCM samples: %w", err)
	}

	// Формируем 64 столбика волновой формы
	const targetBars = 64
	waveform = make([]int, targetBars)

	bucketSize := float64(numSamples) / float64(targetBars)
	for i := 0; i < targetBars; i++ {
		startIdx := int(math.Floor(float64(i) * bucketSize))
		endIdx := int(math.Floor(float64(i+1) * bucketSize))
		if endIdx > numSamples {
			endIdx = numSamples
		}
		if startIdx >= endIdx {
			startIdx = endIdx - 1
			if startIdx < 0 {
				startIdx = 0
			}
		}

		maxPeak := 0
		for j := startIdx; j < endIdx && j < len(samples); j++ {
			s := int(samples[j])
			if s < 0 {
				s = -s
			}
			if s > maxPeak {
				maxPeak = s
			}
		}

		// Нормализация в диапазон 0..1024
		val := int((float64(maxPeak) / 32768.0) * 1024.0)
		if val > 1024 {
			val = 1024
		} else if val < 0 {
			val = 0
		}
		waveform[i] = val
	}

	// 2. Кодируем аудио в компактный Ogg Opus
	tmpOutput, err := os.CreateTemp("", "voice-out-*.ogg")
	if err != nil {
		return nil, waveform, durationMs, fmt.Errorf("failed to create temp output: %w", err)
	}
	tmpOutputPath := tmpOutput.Name()
	tmpOutput.Close()
	defer os.Remove(tmpOutputPath)

	oggCmd := exec.Command("ffmpeg",
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-i", tmpInputPath,
		"-c:a", "libopus",
		"-b:a", "32k",
		"-vbr", "on",
		"-f", "ogg",
		tmpOutputPath,
	)
	var oggErrBuf bytes.Buffer
	oggCmd.Stderr = &oggErrBuf

	if err := oggCmd.Run(); err != nil {
		// Если перекодирование в Opus не удалось, используем исходные данные
		return audioData, waveform, durationMs, nil
	}

	encodedBytes, err := os.ReadFile(tmpOutputPath)
	if err != nil || len(encodedBytes) == 0 {
		return audioData, waveform, durationMs, nil
	}

	return encodedBytes, waveform, durationMs, nil
}
