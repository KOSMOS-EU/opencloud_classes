import { useGettext } from 'vue3-gettext'
import {
  ApplicationInformation,
  defineWebApplication,
  useRouter
} from '@opencloud-eu/web-pkg'

export default defineWebApplication({
  setup() {
    const { $gettext } = useGettext()
    const router = useRouter()

    const appInfo: ApplicationInformation = {
      name: $gettext('Quiz Editor'),
      id: 'quiz-opener',
      icon: 'file-text',
      color: '#0D856F',
      extensions: [
        {
          extension: 'class',
          app: 'text-editor',
          routeName: 'text-editor',
          newFileMenu: {
            menuTitle: () => $gettext('Klassenliste')
          }
        },
        {
          extension: 'quiz',
          app: 'text-editor',
          routeName: 'text-editor',
          newFileMenu: {
            menuTitle: () => $gettext('Quiz file')
          }
        },
        {
          extension: 'quizx',
          app: 'text-editor',
          routeName: 'text-editor'
        }
      ]
    }

    return {
      appInfo,
      routes: []
    }
  }
})
