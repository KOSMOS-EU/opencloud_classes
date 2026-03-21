<template>
  <div class="screencast-caster">
    <div v-if="loading" class="loading">
      <div class="spinner"></div>
      <p>Verbinde...</p>
    </div>

    <div v-else-if="error" class="error-state">
      <div class="error-icon">&#9888;</div>
      <h2>Fehler</h2>
      <p>{{ error }}</p>
      <button @click="initialize" class="retry-btn">Erneut versuchen</button>
    </div>

    <div v-else class="caster-container">
      <div class="header">
        <h1>Bildschirmfreigabe</h1>
        <div class="room-info">
          <span class="room-code">Raum: <strong>{{ roomCode }}</strong></span>
          <span v-if="isStreaming" class="status-badge live">LIVE</span>
          <span v-else class="status-badge offline">Offline</span>
        </div>
      </div>

      <div class="preview-section">
        <video ref="previewVideo" autoplay muted playsinline></video>
        <div v-if="!isStreaming" class="preview-overlay">
          <p>Kein Stream aktiv</p>
        </div>
      </div>

      <div class="controls">
        <button v-if="!isStreaming" @click="startScreenShare" class="start-btn">
          Bildschirm teilen
        </button>
        <button v-else @click="stopScreenShare" class="stop-btn">
          Freigabe beenden
        </button>

        <label class="audio-toggle">
          <input type="checkbox" v-model="includeAudio" :disabled="isStreaming" />
          Audio einbeziehen
        </label>
      </div>

      <div class="viewer-count" v-if="isStreaming">
        <span class="viewer-icon">&#128101;</span>
        {{ viewerCount }} Zuschauer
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
const isStreaming = ref(false)
const includeAudio = ref(false)
const viewerCount = ref(0)
const previewVideo = ref<HTMLVideoElement>()

let pc: RTCPeerConnection | null = null
let ws: WebSocket | null = null
let localStream: MediaStream | null = null

async function initialize() {
  loading.value = true
  error.value = ''

  try {
    // Check room status
    const response = await fetch(`/portal/api/screencast/${roomCode}`)
    if (!response.ok) {
      throw new Error('Raum nicht gefunden')
    }

    const data = await response.json()
    connectWebSocket(data.wsUrl)
  } catch (e: any) {
    error.value = e.message || 'Verbindungsfehler'
  } finally {
    loading.value = false
  }
}

function connectWebSocket(wsUrl: string) {
  // Close existing connection
  if (ws) ws.close()

  // Connect as caster
  const wsUrlWithRole = wsUrl.replace('/view', '/cast')
  ws = new WebSocket(wsUrlWithRole)

  ws.onopen = () => {
    console.log('WebSocket connected as caster')
  }

  ws.onmessage = async (event) => {
    const msg = JSON.parse(event.data)

    switch (msg.type) {
      case 'answer':
        await handleAnswer(msg.payload)
        break
      case 'candidate':
        await handleCandidate(msg.payload)
        break
      case 'viewer_count':
        viewerCount.value = msg.payload.count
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
    isStreaming.value = false
  }
}

async function startScreenShare() {
  try {
    // Get screen share stream
    localStream = await navigator.mediaDevices.getDisplayMedia({
      video: {
        cursor: 'always'
      },
      audio: includeAudio.value
    })

    // Show preview
    if (previewVideo.value) {
      previewVideo.value.srcObject = localStream
    }

    // Handle stream end (user clicks "Stop sharing" in browser)
    localStream.getVideoTracks()[0].onended = () => {
      stopScreenShare()
    }

    // Create peer connection
    pc = new RTCPeerConnection({
      iceServers: [
        { urls: 'stun:stun.l.google.com:19302' }
      ]
    })

    // Add tracks to peer connection
    localStream.getTracks().forEach(track => {
      pc!.addTrack(track, localStream!)
    })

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

    // Create and send offer
    const offer = await pc.createOffer()
    await pc.setLocalDescription(offer)

    if (ws) {
      ws.send(JSON.stringify({
        type: 'offer',
        payload: { sdp: offer.sdp }
      }))
    }

    isStreaming.value = true
  } catch (e: any) {
    console.error('Failed to start screen share:', e)
    error.value = e.message || 'Bildschirmfreigabe fehlgeschlagen'
  }
}

async function handleAnswer(payload: { sdp: string }) {
  if (pc) {
    await pc.setRemoteDescription(new RTCSessionDescription({
      type: 'answer',
      sdp: payload.sdp
    }))
  }
}

async function handleCandidate(payload: { candidate: string; sdpMid?: string; sdpMLineIndex?: number }) {
  if (pc && payload.candidate) {
    await pc.addIceCandidate(new RTCIceCandidate({
      candidate: payload.candidate,
      sdpMid: payload.sdpMid,
      sdpMLineIndex: payload.sdpMLineIndex
    }))
  }
}

function stopScreenShare() {
  // Stop all tracks
  if (localStream) {
    localStream.getTracks().forEach(track => track.stop())
    localStream = null
  }

  // Close peer connection
  if (pc) {
    pc.close()
    pc = null
  }

  // Clear preview
  if (previewVideo.value) {
    previewVideo.value.srcObject = null
  }

  // Notify server
  if (ws) {
    ws.send(JSON.stringify({
      type: 'stop'
    }))
  }

  isStreaming.value = false
}

onMounted(() => {
  initialize()
})

onUnmounted(() => {
  stopScreenShare()
  if (ws) ws.close()
})
</script>

<style scoped>
.screencast-caster {
  min-height: 100vh;
  background: #1a1a2e;
  color: #fff;
}

.loading, .error-state {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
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
  margin-bottom: 20px;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.error-icon {
  font-size: 64px;
  margin-bottom: 20px;
}

.error-state h2 {
  color: #ff6b6b;
  margin-bottom: 10px;
}

.retry-btn {
  margin-top: 20px;
  padding: 12px 24px;
  background: #ff6b6b;
  color: #fff;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  cursor: pointer;
}

.retry-btn:hover {
  background: #ff5252;
}

.caster-container {
  padding: 20px;
  max-width: 1200px;
  margin: 0 auto;
}

.header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
  padding-bottom: 20px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
}

.header h1 {
  margin: 0;
  font-size: 24px;
}

.room-info {
  display: flex;
  align-items: center;
  gap: 16px;
}

.room-code {
  font-family: monospace;
  font-size: 16px;
  opacity: 0.8;
}

.room-code strong {
  color: #4ecdc4;
  font-size: 20px;
}

.status-badge {
  padding: 6px 12px;
  border-radius: 20px;
  font-size: 12px;
  font-weight: 600;
  text-transform: uppercase;
}

.status-badge.live {
  background: #ff4444;
  animation: pulse 2s infinite;
}

.status-badge.offline {
  background: #666;
}

@keyframes pulse {
  0%, 100% {
    box-shadow: 0 0 0 0 rgba(255, 68, 68, 0.4);
  }
  50% {
    box-shadow: 0 0 0 10px rgba(255, 68, 68, 0);
  }
}

.preview-section {
  position: relative;
  background: #000;
  border-radius: 12px;
  overflow: hidden;
  aspect-ratio: 16 / 9;
  margin-bottom: 20px;
}

.preview-section video {
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.preview-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.7);
  color: #888;
  font-size: 18px;
}

.controls {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 24px;
  padding: 20px;
  background: rgba(255, 255, 255, 0.05);
  border-radius: 12px;
  margin-bottom: 20px;
}

.start-btn {
  padding: 16px 32px;
  background: #4ecdc4;
  color: #1a1a2e;
  border: none;
  border-radius: 8px;
  font-size: 18px;
  font-weight: 600;
  cursor: pointer;
  transition: background 0.2s;
}

.start-btn:hover {
  background: #3dbdb5;
}

.stop-btn {
  padding: 16px 32px;
  background: #ff6b6b;
  color: #fff;
  border: none;
  border-radius: 8px;
  font-size: 18px;
  font-weight: 600;
  cursor: pointer;
  transition: background 0.2s;
}

.stop-btn:hover {
  background: #ff5252;
}

.audio-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  user-select: none;
  opacity: 0.9;
}

.audio-toggle input {
  width: 18px;
  height: 18px;
  cursor: pointer;
}

.audio-toggle input:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.viewer-count {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  font-size: 18px;
  opacity: 0.8;
}

.viewer-icon {
  font-size: 24px;
}
</style>
