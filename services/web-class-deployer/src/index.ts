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
import ShareThemaModal from './components/ShareThemaModal.vue'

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
  classFromSpace?: boolean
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

    const classesApiUrl = applicationConfig?.classesApiUrl
    if (!classesApiUrl) {
      console.error('[classes] classesApiUrl nicht konfiguriert! applicationConfig:', JSON.stringify(applicationConfig))
    }

    const classesApiFetch = async (endpoint: string, body: object): Promise<any> => {
      if (!classesApiUrl) {
        throw new Error('Classes API nicht konfiguriert. In apps.yaml fehlt: classes.config.classesApiUrl')
      }
      const url = `${classesApiUrl}${endpoint}`
      let response: Response
      try {
        response = await fetch(url, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Authorization': `Bearer ${authStore.accessToken}`
          },
          body: JSON.stringify(body)
        })
      } catch (e: any) {
        throw new Error(`${url} nicht erreichbar: ${e.message}`)
      }
      if (!response.ok) {
        let errorMsg = `HTTP ${response.status}`
        try {
          const error = await response.json()
          errorMsg = error.error || error.message || errorMsg
        } catch { /* ignore */ }
        throw new Error(`${endpoint}: ${errorMsg}`)
      }
      return response.json()
    }

    const fetchPreview = async (storageId: string, resourcePath: string): Promise<PreviewResponse> => {
      return classesApiFetch('/preview', { storage_id: storageId, resource_path: resourcePath })
    }

    const createShares = async (storageId: string, resourcePath: string, title: string, expirationHours: number, quizzes?: QuizInfo[], enableScreencast?: boolean) => {
      return classesApiFetch('/share', {
        storage_id: storageId,
        resource_path: resourcePath,
        title,
        expiration_hours: expirationHours,
        quizzes: quizzes || [],
        enable_screencast: enableScreencast || false
      })
    }

    const shareThema = async (storageId: string, resourcePath: string, title: string, expirationHours: number) => {
      return classesApiFetch('/share-thema', {
        storage_id: storageId,
        resource_path: resourcePath,
        title,
        expiration_hours: expirationHours
      })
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

    // Handler for "Thema verteilen" — creates one shared link for all students
    const themaHandler = async ({ resources }: FileActionOptions) => {
      const resource = resources[0]
      const storageId = resource.storageId || ''
      const resourcePath = resource.path

      try {
        const preview = await fetchPreview(storageId, resourcePath)

        const formState = reactive({
          taskName: preview.suggestedTaskName,
          expirationHours: 720 // 1 month default for learn topics
        })

        dispatchModal({
          title: 'Thema verteilen',
          customComponent: ShareThemaModal,
          customComponentAttrs: () => ({
            preview,
            formState
          }),
          confirmText: 'Verteilen',
          onConfirm: async () => {
            try {
              const result = await shareThema(storageId, resourcePath, formState.taskName, formState.expirationHours)
              showMessage({
                title: 'Thema verteilt',
                desc: `${result.studentCount} Schüler sehen "${formState.taskName}" jetzt in ihrem Portal`
              })
            } catch (error: any) {
              showErrorMessage({
                title: 'Fehler beim Verteilen',
                desc: error.message || String(error),
                errors: [error]
              })
              throw error
            }
          }
        })
      } catch (error: any) {
        showErrorMessage({
          title: 'Kann Thema nicht verteilen',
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

    // Action for "Thema verteilen" — visible only on folders with oy.app metadata (leaf thema folders)
    const shareThemaAction = computed<FileAction>(() => {
      return {
        name: 'share-thema',
        icon: 'book-open',
        category: 'share',
        label: () => $gettext('Thema verteilen'),
        handler: (args: FileActionOptions) => loadingService.addTask(() => themaHandler(args)),
        isVisible: ({ resources }) => {
          if (resources.length !== 1) return false
          const resource = resources[0]
          if (!resource.isFolder) return false
          // Check for oy.app metadata — marks this as a leaf thema folder
          const app = (resource as any).extraProps?.['oc:oy.app']
          return !!app
        },
        componentType: 'button',
        class: 'oc-files-actions-share-thema'
      }
    })

    const themaActionExtension = computed<ActionExtension>(() => {
      return {
        id: 'com.github.opencloud-eu.classes.share-thema',
        type: 'action',
        extensionPointIds: ['global.files.context-actions'],
        action: unref(shareThemaAction)
      }
    })

    return {
      appInfo,
      extensions: computed(() => [unref(actionExtension), unref(themaActionExtension)])
    }
  }
})
