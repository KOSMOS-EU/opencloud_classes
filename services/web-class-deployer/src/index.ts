import { useGettext } from 'vue3-gettext'
import {
  ApplicationInformation,
  ActionExtension,
  defineWebApplication,
  FileAction,
  FileActionOptions,
  useLoadingService,
  useMessages,
  useModals,
  useAuthStore
} from '@opencloud-eu/web-pkg'
import { computed, unref, ref, reactive } from 'vue'
import ShareWithClassModal from './components/ShareWithClassModal.vue'

const applicationId = 'classes'

interface QuizOption {
  text: string
  correct: boolean
}

interface QuizQuestion {
  id: number
  text: string
  type: string
  options?: QuizOption[]
  solution?: string
}

interface QuizInfo {
  file: string
  type: string
  title: string
  passingScore?: number
  author?: string
  subject?: string
  gradeLevel?: string
  questions?: QuizQuestion[]
}

interface PreviewResponse {
  classFile: string
  students: string[]
  studentCount: number
  suggestedTaskName: string
  quizzes?: QuizInfo[]
}

export default defineWebApplication({
  setup({ applicationConfig }) {
    const { $gettext } = useGettext()
    const loadingService = useLoadingService()
    const { showMessage, showErrorMessage } = useMessages()
    const { dispatchModal } = useModals()
    const authStore = useAuthStore()

    const classesApiUrl = applicationConfig?.classesApiUrl || 'https://classes.brandis.eu/api/v1/classes'

    const fetchPreview = async (storageId: string, resourcePath: string): Promise<PreviewResponse> => {
      let response: Response
      try {
        response = await fetch(`${classesApiUrl}/preview`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Authorization': `Bearer ${authStore.accessToken}`
          },
          body: JSON.stringify({ storage_id: storageId, resource_path: resourcePath })
        })
      } catch (e: any) {
        throw new Error(`Netzwerkfehler: ${e.message || 'Server nicht erreichbar'}`)
      }
      if (!response.ok) {
        let errorMsg = `HTTP ${response.status}`
        try {
          const error = await response.json()
          errorMsg = error.error || error.message || errorMsg
        } catch {
          // JSON parse failed, use status
        }
        throw new Error(`Preview fehlgeschlagen: ${errorMsg}`)
      }
      return response.json()
    }

    const createShares = async (storageId: string, resourcePath: string, title: string, expirationHours: number, quizzes?: QuizInfo[], enableScreencast?: boolean) => {
      let response: Response
      try {
        response = await fetch(`${classesApiUrl}/share`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Authorization': `Bearer ${authStore.accessToken}`
          },
          body: JSON.stringify({
            storage_id: storageId,
            resource_path: resourcePath,
            title,
            expiration_hours: expirationHours,
            quizzes: quizzes || [],
            enable_screencast: enableScreencast || false
          })
        })
      } catch (e: any) {
        throw new Error(`Netzwerkfehler: ${e.message || 'Server nicht erreichbar'}`)
      }
      if (!response.ok) {
        let errorMsg = `HTTP ${response.status}`
        try {
          const error = await response.json()
          errorMsg = error.error || error.message || errorMsg
        } catch {
          // JSON parse failed, use status
        }
        throw new Error(`Shares erstellen fehlgeschlagen: ${errorMsg}`)
      }
      return response.json()
    }

    const handler = async ({ resources }: FileActionOptions) => {
      const resource = resources[0]
      const storageId = resource.storageId || ''
      const resourcePath = resource.path

      try {
        const preview = await fetchPreview(storageId, resourcePath)

        // Shared state that the modal component will update
        const formState = reactive({
          taskName: preview.suggestedTaskName,
          expirationHours: 72,
          enableScreencast: false
        })

        dispatchModal({
          title: 'Verteile an Klasse',
          customComponent: ShareWithClassModal,
          customComponentAttrs: () => ({
            preview,
            formState
          }),
          confirmText: 'Verteilen',
          onConfirm: async () => {
            try {
              const result = await createShares(storageId, resourcePath, formState.taskName, formState.expirationHours, preview.quizzes, formState.enableScreencast)
              let desc = `${result.studentCount} Schüler können jetzt auf ihre Ordner zugreifen`
              if (preview.quizzes && preview.quizzes.length > 0) {
                desc += ` (${preview.quizzes.length} Quiz${preview.quizzes.length > 1 ? 'zes' : ''} verknüpft)`
              }
              if (result.roomCode) {
                desc += ` - Screencast-Code: ${result.roomCode}`
              }
              showMessage({
                title: 'Erfolgreich verteilt',
                desc
              })
            } catch (error: any) {
              showErrorMessage({
                title: 'Fehler beim Verteilen',
                desc: error.message || String(error),
                errors: [error]
              })
              throw error // Re-throw to keep modal open
            }
          }
        })
      } catch (error: any) {
        showErrorMessage({
          title: 'Kann nicht an Klasse verteilen',
          desc: error.message || String(error),
          errors: [error]
        })
      }
    }

    // App info - like ucm-viewer
    const appInfo: ApplicationInformation = {
      name: 'Classes',
      id: applicationId,
      icon: 'group',
      color: '#4CAF50'
    }

    // Action for context menu - exactly like ucm-viewer
    const shareWithClassAction = computed<FileAction>(() => {
      return {
        name: 'share-with-class',
        icon: 'group',
        category: 'share',
        label: () => $gettext('Verteile an Klasse'),
        handler: (args: FileActionOptions) => loadingService.addTask(() => handler(args)),
        isVisible: ({ resources }) => {
          if (resources.length !== 1) return false
          const resource = resources[0]
          return resource.isFolder === true
        },
        componentType: 'button',
        class: 'oc-files-actions-share-with-class'
      }
    })

    const actionExtension = computed<ActionExtension>(() => {
      return {
        id: 'com.github.opencloud-eu.classes.share-with-class',
        type: 'action',
        extensionPointIds: ['global.files.context-actions'],
        action: unref(shareWithClassAction)
      }
    })

    return {
      appInfo,
      extensions: computed(() => [unref(actionExtension)])
    }
  }
})
