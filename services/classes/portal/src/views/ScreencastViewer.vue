<template>
  <div class="screencast-viewer">
    <div v-if="loading" class="loading">
      <div class="spinner"></div>
      <p>Verbinde...</p>
    </div>

    <div v-else-if="error" class="error-state">
      <div class="error-icon">&#9888;</div>
      <h2>Fehler</h2>
      <p>{{ error }}</p>
      <button @click="checkStatus" class="retry-btn">Erneut versuchen</button>
    </div>

    <div v-else-if="!isActive" class="waiting-state">
      <div class="waiting-icon">&#128250;</div>
      <h2>Warte auf Bildschirmfreigabe</h2>
      <p>Der Lehrer hat die Übertragung noch nicht gestartet.</p>
      <p class="room-code">Raum-Code: <strong>{{ roomCode }}</strong></p>
      <button @click="checkStatus" class="refresh-btn">Aktualisieren</button>
    </div>

    <div v-else class="stream-container">
      <video ref="videoEl" autoplay playsinline muted></video>
      <div class="controls">
        <span class="status-indicator">
          <span class="live-dot"></span>
          LIVE
        </span>
        <button @click="toggleFullscreen" class="fullscreen-btn">
          &#x26F6; Vollbild
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()
const roomCode = route.params.roomCode as string

const loading = ref(true)
const error = ref('')
const isActive = ref(false)
const videoEl = ref<HTMLVideoElement>()

let pc: RTCPeerConnection | null = null
let ws: WebSocket | null = null
let iceServers: RTCIceServer[] = [{ urls: 'stun:stun.l.google.com:19302' }]

async function checkStatus() {
  loading.value = true
  error.value = ''

  try {
    const response = await fetch(`/portal/api/screencast/${roomCode}`)
    if (!response.ok) {
      throw new Error('Raum nicht gefunden')
    }

    const data = await response.json()
    isActive.value = data.isActive

    // Use ICE servers from API (includes TURN)
    if (data.iceServers && data.iceServers.length > 0) {
      iceServers = data.iceServers
      console.log('Using ICE servers from API:', iceServers.length)
    }

    if (isActive.value) {
      // Build WebSocket URL from current origin (API may return wrong domain)
      const wsProtocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
      const wsUrl = `${wsProtocol}//${window.location.host}/ws/screencast/${roomCode}/view`
      connectToStream(wsUrl)
    }
  } catch (e: any) {
    error.value = e.message || 'Verbindungsfehler'
  } finally {
    loading.value = false
  }
}

function connectToStream(wsUrl: string) {
  // Close existing connections
  if (ws) ws.close()
  if (pc) pc.close()

  // Create WebSocket connection
  ws = new WebSocket(wsUrl + `?student_id=${localStorage.getItem('studentId') || 'viewer'}`)

  ws.onopen = () => {
    console.log('WebSocket connected')
  }

  ws.onmessage = async (event) => {
    const msg = JSON.parse(event.data)

    switch (msg.type) {
      case 'offer':
        await handleOffer(msg.payload)
        break
      case 'candidate':
        await handleCandidate(msg.payload)
        break
      case 'status':
        isActive.value = msg.payload.isActive
        break
      case 'error':
        error.value = msg.payload.message
        break
    }
  }

  ws.onerror = () => {
    error.value = 'WebSocket Verbindungsfehler'
  }

  ws.onclose = () => {
    console.log('WebSocket closed')
    isActive.value = false
  }
}

async function handleOffer(payload: { sdp: string }) {
  // Create peer connection with STUN/TURN from API
  pc = new RTCPeerConnection({ iceServers })

  // Handle incoming tracks
  pc.ontrack = (event) => {
    console.log('Received track:', event.track.kind, 'streams:', event.streams.length)
    console.log('Track state:', event.track.readyState, 'muted:', event.track.muted)

    if (videoEl.value) {
      // Try to use the stream if available, otherwise create one from the track
      if (event.streams && event.streams[0]) {
        console.log('Using stream from event')
        videoEl.value.srcObject = event.streams[0]
      } else {
        // Create a new MediaStream with the track if no stream is provided
        console.log('Creating MediaStream from track')
        const stream = new MediaStream([event.track])
        videoEl.value.srcObject = stream
      }

      // Debug video element state
      console.log('Video element:', {
        readyState: videoEl.value.readyState,
        paused: videoEl.value.paused,
        muted: videoEl.value.muted,
        srcObject: videoEl.value.srcObject ? 'set' : 'null'
      })

      // Try to play (needed for some browsers)
      videoEl.value.play().catch(e => console.log('Play error:', e))

      // Start stats monitoring
      startStatsMonitoring()
    }

    // Monitor track for data
    event.track.onunmute = () => {
      console.log('Track unmuted - receiving data')
    }
    event.track.onmute = () => {
      console.log('Track muted')
    }
  }

  // WebRTC Stats monitoring
  function startStatsMonitoring() {
    setInterval(async () => {
      if (!pc) return
      const stats = await pc.getStats()
      stats.forEach(report => {
        if (report.type === 'inbound-rtp' && report.kind === 'video') {
          console.log('VIDEO STATS:', {
            packetsReceived: report.packetsReceived,
            bytesReceived: report.bytesReceived,
            packetsLost: report.packetsLost,
            framesDecoded: report.framesDecoded,
            framesDropped: report.framesDropped,
            frameWidth: report.frameWidth,
            frameHeight: report.frameHeight,
            framesPerSecond: report.framesPerSecond,
            keyFramesDecoded: report.keyFramesDecoded,
            totalDecodeTime: report.totalDecodeTime,
            jitter: report.jitter
          })
        }
      })
    }, 2000)
  }

  // Handle ICE candidates
  pc.onicecandidate = (event) => {
    if (event.candidate && ws) {
      ws.send(JSON.stringify({
        type: 'candidate',
        payload: {
          candidate: event.candidate.candidate,
          sdpMid: event.candidate.sdpMid,
          sdpMLineIndex: event.candidate.sdpMLineIndex
        }
      }))
    }
  }

  pc.onconnectionstatechange = () => {
    console.log('Connection state:', pc?.connectionState)
  }

  // Set remote description (offer from server)
  await pc.setRemoteDescription(new RTCSessionDescription({
    type: 'offer',
    sdp: payload.sdp
  }))

  // Create and send answer
  const answer = await pc.createAnswer()
  await pc.setLocalDescription(answer)

  if (ws) {
    ws.send(JSON.stringify({
      type: 'answer',
      payload: { sdp: answer.sdp }
    }))
  }
}

async function handleCandidate(payload: { candidate: string; sdpMid?: string; sdpMLineIndex?: number }) {
  if (pc && payload.candidate) {
    // Ensure at least one of sdpMid or sdpMLineIndex is set (browser requirement)
    const candidate: RTCIceCandidateInit = {
      candidate: payload.candidate,
      sdpMid: payload.sdpMid ?? '0',
      sdpMLineIndex: payload.sdpMLineIndex ?? 0
    }
    await pc.addIceCandidate(candidate)
  }
}

function toggleFullscreen() {
  if (!videoEl.value) return

  if (document.fullscreenElement) {
    document.exitFullscreen()
  } else {
    videoEl.value.requestFullscreen()
  }
}

onMounted(() => {
  checkStatus()
})

onUnmounted(() => {
  if (ws) ws.close()
  if (pc) pc.close()
})
</script>

<style scoped>
.screencast-viewer {
  min-height: 100vh;
  background: #1a1a2e;
  color: #fff;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
}

.loading, .error-state, .waiting-state {
  text-align: center;
  padding: 40px;
}

.spinner {
  width: 48px;
  height: 48px;
  border: 4px solid rgba(255, 255, 255, 0.3);
  border-top-color: #fff;
  border-radius: 50%;
  animation: spin 1s linear infinite;
  margin: 0 auto 20px;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.error-icon, .waiting-icon {
  font-size: 64px;
  margin-bottom: 20px;
}

.error-state h2 {
  color: #ff6b6b;
  margin-bottom: 10px;
}

.waiting-state h2 {
  margin-bottom: 10px;
}

.room-code {
  margin-top: 20px;
  font-size: 18px;
  opacity: 0.8;
}

.room-code strong {
  font-family: monospace;
  font-size: 24px;
  color: #4ecdc4;
}

.retry-btn, .refresh-btn {
  margin-top: 20px;
  padding: 12px 24px;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  cursor: pointer;
  transition: background 0.2s;
}

.retry-btn {
  background: #ff6b6b;
  color: #fff;
}

.retry-btn:hover {
  background: #ff5252;
}

.refresh-btn {
  background: #4ecdc4;
  color: #1a1a2e;
}

.refresh-btn:hover {
  background: #3dbdb5;
}

.stream-container {
  width: 100vw;
  height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #000;
  overflow: hidden;
}

video {
  max-width: 100%;
  max-height: 100%;
  width: auto;
  height: auto;
  object-fit: contain;
  background: #000;
}

.controls {
  position: fixed;
  bottom: 20px;
  left: 50%;
  transform: translateX(-50%);
  display: flex;
  align-items: center;
  gap: 20px;
  padding: 12px 24px;
  background: rgba(0, 0, 0, 0.7);
  border-radius: 30px;
  backdrop-filter: blur(10px);
}

.status-indicator {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #ff4444;
  font-weight: 600;
}

.live-dot {
  width: 10px;
  height: 10px;
  background: #ff4444;
  border-radius: 50%;
  animation: blink 1s infinite;
}

@keyframes blink {
  50% { opacity: 0.5; }
}

.fullscreen-btn {
  padding: 8px 16px;
  background: rgba(255, 255, 255, 0.2);
  border: none;
  border-radius: 20px;
  color: #fff;
  cursor: pointer;
  transition: background 0.2s;
}

.fullscreen-btn:hover {
  background: rgba(255, 255, 255, 0.3);
}
</style>
