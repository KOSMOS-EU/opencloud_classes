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
let iceServers: RTCIceServer[] = [{ urls: 'stun:stun.l.google.com:19302' }]
let remoteDescriptionSet = false
let pendingCandidates: RTCIceCandidateInit[] = []

async function initialize() {
  loading.value = true
  error.value = ''

  try {
    // Check room status and get ICE servers
    const response = await fetch(`/portal/api/screencast/${roomCode}`)
    if (!response.ok) {
      throw new Error('Raum nicht gefunden')
    }
    const data = await response.json()

    // Use ICE servers from API (includes TURN)
    if (data.iceServers && data.iceServers.length > 0) {
      iceServers = data.iceServers
      console.log('Using ICE servers from API:', JSON.stringify(iceServers))
    }

    // Build WebSocket URL from current origin (API may return wrong domain)
    const wsProtocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const wsUrl = `${wsProtocol}//${window.location.host}/ws/screencast/${roomCode}/cast`
    connectWebSocket(wsUrl)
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
  ws = new WebSocket(wsUrl)

  ws.onopen = () => {
    console.log('WebSocket connected as caster')
  }

  ws.onmessage = async (event) => {
    const msg = JSON.parse(event.data)
    console.log('WS message:', msg.type, msg.payload ? 'has payload' : 'no payload')

    if (!msg.payload && msg.type !== 'status') {
      console.warn('Message without payload:', msg)
      return
    }

    switch (msg.type) {
      case 'answer':
        await handleAnswer(msg.payload)
        break
      case 'candidate':
        if (msg.payload) await handleCandidate(msg.payload)
        break
      case 'viewer_count':
        if (msg.payload) viewerCount.value = msg.payload.count
        break
      case 'error':
        if (msg.payload) error.value = msg.payload.message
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
  // Reset state for new connection
  remoteDescriptionSet = false
  pendingCandidates = []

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

    // Create peer connection with STUN/TURN from API
    const pcId = Date.now()
    console.log('Creating RTCPeerConnection #' + pcId + ' with iceServers:', JSON.stringify(iceServers))
    pc = new RTCPeerConnection({ iceServers })
    ;(pc as any)._id = pcId

    // Add tracks to peer connection
    localStream.getTracks().forEach(track => {
      pc!.addTrack(track, localStream!)
    })

    // Handle ICE candidates
    pc.onicecandidate = (event) => {
      if (event.candidate && ws) {
        const candidateType = event.candidate.candidate.includes('relay') ? 'RELAY' :
                              event.candidate.candidate.includes('srflx') ? 'SRFLX' : 'HOST'
        console.log('ICE candidate:', candidateType, event.candidate.candidate.substring(0, 80))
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

    pc.oniceconnectionstatechange = () => {
      console.log('ICE connection state:', pc?.iceConnectionState)
      if (pc?.iceConnectionState === 'connected') {
        console.log('ICE CONNECTED!')
        isStreaming.value = true
      } else if (pc?.iceConnectionState === 'failed') {
        console.log('ICE FAILED')
        error.value = 'Verbindung fehlgeschlagen'
      }
    }

    pc.onconnectionstatechange = () => {
      console.log('Connection state:', pc?.connectionState)
    }

    pc.onicegatheringstatechange = () => {
      console.log('PC#' + (pc as any)?._id, 'ICE gathering state:', pc?.iceGatheringState)
      if (pc?.iceGatheringState === 'complete') {
        console.log('ICE gathering complete!')
      }
    }

    // Create and send offer
    console.log('Creating offer...')
    const offer = await pc.createOffer()
    console.log('Offer created, setting local description...')
    await pc.setLocalDescription(offer)
    console.log('Local description set, sending offer via WS...')

    if (ws) {
      ws.send(JSON.stringify({
        type: 'offer',
        payload: { sdp: offer.sdp }
      }))
      console.log('Offer sent')
    }

    // Note: isStreaming will be set to true when ICE connects
    // isStreaming.value = true
  } catch (e: any) {
    console.error('Failed to start screen share:', e)
    error.value = e.message || 'Bildschirmfreigabe fehlgeschlagen'
  }
}

async function handleAnswer(payload: { sdp: string }) {
  if (pc) {
    console.log('Setting remote description (answer), PC state:', pc.signalingState)
    console.log('Answer SDP ice-ufrag:', payload.sdp.match(/a=ice-ufrag:(\S+)/)?.[1])
    console.log('Local SDP ice-ufrag:', pc.localDescription?.sdp.match(/a=ice-ufrag:(\S+)/)?.[1])
    try {
      await pc.setRemoteDescription(new RTCSessionDescription({
        type: 'answer',
        sdp: payload.sdp
      }))
      console.log('Remote description set, PC state:', pc.signalingState)
      remoteDescriptionSet = true

      // Process any candidates that arrived before remote description was set
      if (pendingCandidates.length > 0) {
        console.log('Processing', pendingCandidates.length, 'pending candidates')
        for (const candidate of pendingCandidates) {
          await pc.addIceCandidate(candidate)
        }
        pendingCandidates = []
      }
    } catch (e) {
      console.error('Failed to set remote description:', e)
    }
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

    if (!remoteDescriptionSet) {
      // Queue candidate until remote description is set
      console.log('Queuing candidate (remote description not set yet)')
      pendingCandidates.push(candidate)
    } else {
      await pc.addIceCandidate(candidate)
    }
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
