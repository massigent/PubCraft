package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

// -------------------------------------------------------------- stili libro

// Ornamenti decorativi SVG autentici
const pubcraftSwashSVG = "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 288 96'%3E%3Cpath d='M243.442 20.752c0 3.5-2.226 6.372-6.668 8.628-4.454 2.25-11.172 3.524-20.172 3.828-.21 3-1.258 6.046-3.148 9.148 3.61 1.106 6.75 3 9.446 5.704 2.704 2.698 4.054 5.944 4.054 9.75 0 3.398-1.172 6.55-3.528 9.446s-5.39 5.39-9.14 7.5c-3.75 2.102-7.972 3.726-12.668 4.87-4.7 1.142-9.398 1.724-14.11 1.724-3.398 0-6.808-.278-10.2-.84-3.396-.548-7.146-1.462-11.25-2.766-4.114-1.3-8.778-3.058-14.028-5.25-5.25-2.2-11.528-4.946-18.828-8.25a296.124 296.124 0 01-11.102 7.722c-3.7 2.45-7.348 4.582-10.95 6.376-3.602 1.794-7.148 3.222-10.648 4.28-3.5 1.048-6.902 1.58-10.204 1.58-4.996 0-9.07-1.228-12.226-3.68-3.148-2.446-4.976-5.63-5.472-9.516-1.102.202-2.652.422-4.648.664-2 .262-3.95.376-5.852.376-3.3 0-6.352-.432-9.148-1.288-2.796-.856-5.25-2.106-7.352-3.75a16.764 16.764 0 01-4.872-6.08c-1.152-2.382-1.726-5.132-1.726-8.25 0-4.296 1.296-8.026 3.898-11.172 2.602-3.148 6-5.746 10.2-7.796 4.2-2.046 8.95-3.578 14.25-4.578 5.3-1 10.652-1.5 16.05-1.5.796-2.598 2.328-4.922 4.578-6.976 2.25-2.046 4.95-3.796 8.102-5.25 3.148-1.45 6.68-2.546 10.578-3.296a62.583 62.583 0 0111.852-1.128c3.496 0 7.32.324 11.476.98 4.144.648 8.32 1.45 12.524 2.398 4.196.954 8.266 1.98 12.226 3.078a1624.86 1624.86 0 0110.578 3c4.996-2.5 9.696-4.454 14.102-5.852 4.398-1.394 9.304-2.098 14.708-2.098 2.484 0 5.042.356 7.636 1.05 2.594.696 4.75 1.5 6.438 2.398 2.898-1 5.958-1.894 9.152-2.7 3.2-.796 6.796-1.2 10.804-1.2 4.692 0 8.418.876 11.168 2.624 2.75 1.748 4.12 3.796 4.12 6.092zm-110.248 20.1c-6.102-2.102-11.528-3.876-16.274-5.328-4.75-1.444-8.976-2.644-12.67-3.596-3.704-.95-6.954-1.654-9.75-2.102-2.8-.454-5.25-.726-7.348-.828l-.3 2.25c-.3 2.204-.204 4 .3 5.398.496 1.406 1.176 2.5 2.02 3.3.848.796 1.754 1.376 2.704 1.73.946.352 1.77.52 2.476.52.3 0 .372.128.218.372-.148.254-.472.324-.968.23-.704 0-1.676-.2-2.93-.602-1.246-.394-2.454-1.05-3.602-1.95-1.144-.898-2.144-2.074-3-3.524-.852-1.446-1.27-3.226-1.27-5.328 0-.898.102-1.746.3-2.546-4.304 0-8.73.324-13.282.976-4.546.652-8.672 1.828-12.376 3.528-3.696 1.708-6.726 4.074-9.07 7.122-2.352 3.054-3.524 6.93-3.524 11.626 0 6 1.624 10.628 4.872 13.876 3.248 3.248 7.476 4.872 12.672 4.872 2 0 3.95-.102 5.852-.298 1.894-.202 3.394-.452 4.5-.75.094-2.902.898-5.48 2.398-7.73s3.5-4.196 6-5.852c2.504-1.648 5.296-2.894 8.402-3.75 3.102-.856 6.296-1.266 9.598-1.266 2.898 0 5.726.27 8.48.82 2.746.548 4.672.97 5.77 1.278a261.25 261.25 0 009.902-6 466.17 466.17 0 009.9-6.448zm-22.792 14.25c-1.304-.598-3.128-1.146-5.48-1.652-2.352-.49-4.624-.75-6.82-.75-5.906 0-10.8 1.156-14.7 3.456-3.902 2.3-5.852 5.652-5.852 10.046v1.204c0 .5.046.898.148 1.2 2.102-.496 4.55-1.246 7.352-2.25 2.792-.996 5.7-2.122 8.7-3.376 3-1.242 5.976-2.542 8.922-3.888 2.952-1.364 5.526-2.688 7.73-3.99zm21.448 8.552a526.336 526.336 0 01-10.726-4.426c-3.656-1.544-6.726-2.716-9.23-3.53-4.5 2.308-9.472 4.678-14.922 7.132-5.454 2.456-11.778 4.784-18.976 6.976.696 3.5 2.52 6.294 5.476 8.388 2.946 2.112 6.372 3.148 10.274 3.148 3.196 0 6.426-.508 9.672-1.5 3.25-1.004 6.496-2.34 9.75-3.974a86.157 86.157 0 009.598-5.69c3.152-2.14 6.178-4.32 9.084-6.524zm28.2-39.902c-3.208-1-6.878-2.098-11.03-3.296a442.362 442.362 0 00-12.602-3.454 193.844 193.844 0 00-12.296-2.77c-3.958-.75-7.328-1.128-10.128-1.128-7.5 0-13.554 1.2-18.152 3.602-4.602 2.398-7.402 6.102-8.398 11.098 5.296.2 12.176 1.004 20.624 2.402 8.458 1.394 18.23 4 29.332 7.796 1.2-.796 2.746-1.82 4.648-3.07a224.47 224.47 0 016.152-3.898c2.204-1.352 4.352-2.672 6.446-3.972 2.1-1.306 3.904-2.408 5.404-3.31zm-7.2 24.454c-2.396-.902-5.274-1.976-8.626-3.23a658.83 658.83 0 00-9.676-3.52 507.986 507.986 0 01-9.75 6.226c-3.3 2.054-6.554 4.07-9.75 6.074 1.2.304 2.624.726 4.27 1.278 1.648.55 3.394 1.148 5.25 1.8 1.856.648 3.726 1.328 5.628 2.024a97.95 97.95 0 015.25 2.108c3-2.3 5.93-4.476 8.778-6.53 2.848-2.054 5.726-4.134 8.626-6.23zm69.752 9.744c0-7.884-3.352-12.744-10.05-14.544-2.602 3.5-6.45 6.37-11.554 8.626-5.098 2.25-11.394 3.374-18.894 3.374-2.398 0-4.624-.146-6.676-.456a47.129 47.129 0 01-6.222-1.348 116.453 116.453 0 01-6.75-2.168 272.6 272.6 0 00-8.25-2.782 606.44 606.44 0 00-8.624 6.296 627.121 627.121 0 01-8.774 6.454c2.796 1.108 6.454 2.626 10.954 4.574 4.5 1.958 9.32 3.866 14.476 5.708a183.078 183.078 0 0015.826 4.876c5.39 1.394 10.382 2.098 15 2.098 3.5 0 6.996-.348 10.5-1.05 3.5-.696 6.676-1.868 9.528-3.524a20.518 20.518 0 006.898-6.372c1.724-2.604 2.612-5.86 2.612-9.762zm-41.704-28.494a678.603 678.603 0 00-9.528-2.48c-3.75-.95-7.074-1.872-9.972-2.77-1.886 1.2-3.95 2.476-6.14 3.82a449.982 449.982 0 00-6.376 3.976 381.345 381.345 0 01-5.78 3.602c-1.798 1.106-3.254 2.05-4.348 2.852 1.5.496 3.126 1.07 4.874 1.728a343.96 343.96 0 009.97 3.524c1.5.504 2.746.898 3.75 1.2a283.346 283.346 0 0111.626-8.024 316.173 316.173 0 0111.924-7.428zm32.098 3.75c-4.102 0-8.648-.23-13.644-.68-5.008-.45-10.554-1.324-16.648-2.628a194.624 194.624 0 00-12.216 7.282 176.687 176.687 0 00-11.626 8.172c6 2.3 11.646 4.154 16.95 5.546 5.294 1.406 9.394 2.112 12.3 2.112 5.394 0 9.972-.876 13.722-2.624 3.75-1.748 6.622-4.226 8.622-7.422-.602-.2-1.696-.3-3.3-.3-.89 0-2.032.078-3.372.23a18.393 18.393 0 00-3.828.828c-.398.204-.648.148-.75-.148-.11-.304.102-.554.602-.75.898-.398 2.11-.704 3.61-.906 1.5-.196 2.942-.296 4.356-.296.614 0 1.188.024 1.804.078.602.046 1.054.07 1.352.07a20.823 20.823 0 001.418-4.196c.34-1.5.554-2.974.648-4.368zm-8.394-15.904c-1.304-1-3.078-1.824-5.328-2.476-2.25-.652-4.422-.976-6.528-.976-4.402 0-8.602.574-12.598 1.726-4.008 1.152-8.402 2.922-13.208 5.32 1.308.406 2.932.876 4.874 1.43 1.95.55 3.894 1.106 5.864 1.648 1.946.55 3.714 1.028 5.32 1.422 1.598.406 2.696.704 3.304.902 1.594-.902 3.27-1.8 5.02-2.7a512.407 512.407 0 015.176-2.628c1.7-.856 3.254-1.606 4.652-2.25 1.392-.648 2.542-1.118 3.452-1.418zm8.25 14.404c.196-2.598-.43-5.206-1.876-7.8-1.454-2.598-3.176-4.546-5.176-5.852-1 .398-2.278.926-3.824 1.57a72.807 72.807 0 00-4.8 2.25c-1.644.856-3.286 1.708-4.878 2.554-1.618.848-3 1.624-4.2 2.32 1.5.398 3.286.876 5.336 1.43 2.04.55 4.16 1.07 6.368 1.57a97.51 97.51 0 006.676 1.27c2.24.362 4.366.582 6.374.688zm26.09-10.204c0-2.192-.996-4.07-3-5.628-1.992-1.546-5.106-2.32-9.292-2.32-3.704 0-6.86.3-9.458.902a57.075 57.075 0 00-7.792 2.398c2.296 1.5 4.124 3.704 5.472 6.602 1.336 2.894 1.918 5.7 1.714 8.398 6.8 0 12.222-.876 16.286-2.628 4.054-1.748 6.07-4.322 6.07-7.724z' fill='%231c1a17' fill-rule='evenodd'/%3E%3C/svg%3E"
const pubcraftFellFlowerSVG = "data:image/svg+xml,%3Csvg%20fill%3D%22%231b1917%22%20width%3D%22144%22%20height%3D%2272%22%20xmlns%3D%22http%3A//www.w3.org/2000/svg%22%3E%3Cpath%20d%3D%22M76.664%2022.303v.252c0%20.332.082.672.41.672h.176c1.6-.754%202.438-2.268%203.943-3.107%202.438-1.342%206.135-1.428%208.824-1.428h2.016c.422.082%204.377%201.26%205.631%201.68%202.438.84%204.289%202.855%206.223%204.283.164.084%201.09.76%201.172.842.252.17.844.586.844.586h1.676c.082%200%20.504.252.586.252.094%200%201.354.252%201.688.338h.164c1.26%200%201.26-1.936%201.26-2.777%200-1.088-1.09-1.678-1.09-2.688v-.252c.586-1.008%201.342-1.176%202.438-1.176%203.527%200%209.75%204.371%209.75%208.154%200%20.844-.34%201.512-.34%202.355%200%20.082.094.504.094.586.504.08%203.105.25%203.609.332h2.854c.428%200%201.605.172%201.688.252.252.17%201.688%201.514%202.021%202.018.756.926.926%202.102.926%203.191%200%201.008-.088%202.77-1.178%203.273-.17.086-1.014.258-1.178.336%200%200-.422.168-.592.254-.416.25-1.852%201.01-1.928%201.09-.34.25-.34.342-.34.588v.34c.756%201.936%202.268%203.363%204.447%203.363.504%200%201.09-.34%201.518-.592.164-.332%201.008-1.938%201.172-2.268.088-.174.68-.504.844-.504%201.342%200%202.273%202.268%202.273%203.363%200%203.689-3.281%204.535-6.311%204.535-1.764%200-3.439-.662-5.051-1.428-.164-.084-1.512-.754-1.676-.834h-.164c-1.266%200-1.436%201.842-1.852%202.607-.082.078-.756%201.008-.844%201.086-.75%201.008-1.676%202.867-3.111%203.113a12.542%2012.542%200%2001-3.023.336c-3.281%200-4.793-3.527-6.393-5.715-.082-.168-1.254-1.512-1.342-1.68-.416-.762-.416-2.607-1.6-2.607h-.416c-1.354%201.521-2.525%202.865-4.541%202.865-1.348%200-1.77-.426-2.859-1.434-2.355-2.109-2.438-4.289-3.363-7.398-.252-.586-.598-1.008-.598-1.684%200-.166%200-.586.258-.586h4.289c.082%200%20.932-.332%201.09-.504%201.348-1.008%201.764-3.023%201.764-4.629%200-3.613-4.365-7.23-7.143-8.742-.082-.084-1.008-.252-1.09-.252-.34-.168-2.613-1.092-2.859-1.176h-.844c-.164%200-.75-.17-.838-.252-.34%200-1.852-.084-2.186-.084-3.695%200-4.285.672-7.225%202.352-.084%200-.504.252-.504.252-1.854.766-2.943%201.773-2.943%203.793v.422c0%20.67.086%201.342.67%201.764h3.951c.162%200%201.344.254%201.674.586.51.424%202.279%202.268%202.533%202.52%201.766%202.016.584%205.041%203.443%206.217.164.17.834.334.834.334.174%200%201.512-.504%201.686-.586h.33c.258%200%20.42%200%20.512.252.082.334.504%201.846.586%202.268v.34c0%202.936-1.176%206.223-4.545%206.223h-1.088c-.172%200-1.514-.516-1.766-.598-.252%200-1.344.164-1.602.164%200%20.176-.082.844-.082%201.014%200%20.088.25.756.34.838v1.19c0%20.076.504.75.504.832v.252c-.923%202.935-3.53%205.373-6.811%205.373-2.016%200-3.105-2.859-4.365-2.859h-.428c-1.344%201.09-3.275%202.613-5.125%202.613-2.355%200-6.557-1.02-6.557-4.125%200-1.348.592-2.52%201.771-3.281h.25c1.17%200%20.84%203.193%202.27%203.949.25.176%201.428.586%201.68.586.617.088%202.889-1.928%202.889-2.689v-.164c-.67-.926-2.523-.762-2.857-1.43%200-.082.252-.762.252-.844-.846%200-1.682-.252-2.527-.252h-.252c-.082%200-.756.252-.836.252h-.172c-1.09%200-2.27-.504-3.277-.844-2.771-.838-4.289-1.43-4.289-4.693%200-1.102.252-2.279%201.176-2.947.252%200%20.846.082%201.35.082.588%200%201.092-.082%201.26-.082.756-.17%201.766-1.09%202.27-1.682.082-.592.504-3.193.504-3.697v-2.016c.252-2.268%203.365-3.363%205.301-3.363h.08c.504%200%201.684.252%201.768.252.086%200%20.756.504.844.586h.586c1.008%200%202.016-1.26%202.016-2.27%200-.676-.078-1.008-.334-1.684-2.016-2.355-4.123-4.285-7.141-5.123-.252-.084-1.01-.252-1.098-.336h-.838c-.17%200-1.26-.504-1.43-.504-.586-.168-2.355-.334-2.859-.334h-.256c-4.033.838-6.887%202.688-9.912%205.375-1.68%201.512-3.441%204.875-3.441%207.143v.584c.504%202.27%202.018%203.117%204.285%203.117%202.609%200%203.945-2.613%204.961-2.613h.164c0%20.088.25.252.25.34v.252l-.248.262v1.17c-.338%201.684-1.26%203.193-2.268%204.541-2.688%203.363-2.941%205.209-7.393%206.217-.178.088-1.012.258-1.186.334h-.252c-1.098%200-2.771-.504-3.441-1.43-.084-.164-.756-1.336-.838-1.436-.086-.086-.422-.504-.504-.586h-.342c-1.854.586-2.27%202.689-3.367%203.943-2.346%202.701-4.871%204.635-8.488%204.635-3.361%200-4.955-2.689-6.553-5.133-.168%200-.756-.076-.846-.076-1.178%200-1.596.504-2.604.932-1.588.58-3.607%201.084-5.371%201.084-.088%200-.764-.252-.844-.252-2.521-.756-5.711-1.934-5.711-4.951v-.504c0-.68.08-1.523.588-1.939.334-.252%201.348-.838%201.428-.838h1.34c.592%200%201.268.082%201.52.586-.424.838-1.52%201.26-1.52%202.186%200%20.756.254.922.924%201.18.254%200%201.432.08%201.684.08.504%200%201.68-.08%201.764-.08.088%200%201.262-.504%201.348-.59.84-.258%202.102-.512%202.102-1.52%200-.086-.082-.412-.082-.412-.582-1.35-1.684-1.436-2.014-2.027-.352-.732-1.107-2.578-1.107-3.674%200-1.594.756-2.098%201.428-3.363%200-.08.17-1.088.254-1.18.168-.08%201.512-.756%201.682-.836.166-.08%201.006-.756%201.174-.838.504-.338%201.26-.338%201.932-.338h.76c1.592%200%202.938.592%204.535.592.844%200%201.016-.758%201.266-1.348v-.336c-.094-.252-.758-2.271-.848-2.523v-.168c0-2.855%202.268-4.367%204.289-6.051.084-.082.76-.838.84-.924.51-.342%201.52-.51%201.938-.51.252-.084%202.018-.252%202.611-.336h.252c.414.084%201.586.252%201.68.336.084%200%20.252.168.336.252.076.168.504.756.58.84v.168c0%20.504-.504%201.008-.92%201.26-.09.084-1.516%201.014-1.68%201.176-.34.252-1.684%201.596-1.934%201.936-.084.086-.084.258-.084.338%200%201.01%202.182%201.684%203.025%201.684%201.68%200%203.529-1.432%204.953-2.016.09%200%201.01-.252%201.18-.252.42-.172%202.184-.756%202.52-.84%201.008-.42%201.68-1.262%202.527-1.766.334-.174%201.934-.93%202.266-1.098.086-.082.928-.25%201.18-.25%201.68-.422%203.189-.926%204.789-1.43.342%200%201.932-.082%202.273-.082h1.512c3.191%200%206.385.082%208.994%202.016.084.082%201.678%201.512%202.27%202.016.588.504.756%201.178%201.43%201.682.082-.084.252-.504.334-.588v-.248c-.082-.168-.504-.756-.586-.842-.094-.504-.256-2.688-.344-3.113v-.584c.504-1.26.924-2.268%202.273-2.268%201.766%200%202.604%201.844%202.604%203.359-.004.835-.338%201.593-.338%202.525zm-34.293%207.73h-.924c-1.682%200-2.939.418-4.451.838-1.098.338-1.352.172-2.273.59-3.277%201.426-7.729%203.695-7.729%207.9%200%201.26%201.17%201.764%202.354%201.764.844%200%203.188-1.09%203.943-1.764.252-.17%202.021-2.016%202.277-2.268.924-.844%202.016-1.514%202.854-2.521.09-.17%201.016-1.26%201.098-1.432.078-.08.92-.428%201.172-.584.082%200%201.008-.17%201.09-.252.252-.172%201.26-1.18%201.43-1.43l-.841-.841zm32.611%202.276c-.084%200-.338-.086-.422-.086-.928%200-1.182%201.934-1.262%202.605-.08.252-.252%202.098-.252%202.27-.082.164-.586%201.088-.586%201.172-.34.762-.594%202.023-.594%202.863%200%201.686%201.512%202.859%203.031%202.859%202.604%200%203.523-2.102%203.523-4.449.002-2.701-1.334-5.475-3.438-7.234zm6.299%2018.566c0-.34%200-.674-.41-.674h-.17c-.68%200-3.873.258-4.541.258-.34.082-.34.34-.34.586v.258c.094.164.926%201.084%201.178%201.43.252.328%201.096%201.09%201.096%201.166h.668c1.512%200%202.52-1.166%202.52-2.689l-.001-.335zm37.395-12.861c-1.336-1.426-5.039-3.779-6.967-3.779-.586%200-1.26.17-1.26%201.094v.082c.082.252%201.008%202.016%201.178%202.268%200%20.08.17.838.258.838.076.086.75.508.838.59.076.08.252.254.328.254.932%201.512%201.939%202.691%203.117%204.031.932%201.102%201.6%202.275%203.281%202.275%201.26%200%202.098-.844%202.098-2.025v-.834c-.68-1.683-1.518-3.529-2.871-4.794z%22%20fill-rule%3D%22evenodd%22/%3E%3C/svg%3E"
const pubcraftHederaSVG = "data:image/svg+xml,%3Csvg%20fill%3D%22%234a4237%22%20width%3D%2272%22%20height%3D%2264%22%20xmlns%3D%22http%3A//www.w3.org/2000/svg%22%3E%3Cpath%20d%3D%22M19.61%2021.36c.51-2.502%202.415-3.951%204.322-3.951%202.191%200%204.214%201.45%204.214%204.12%200%201.78-1.012%203.62-2.134%205.115a63.865%2063.865%200%2001-1.798%201.948c2.81%202.337%207.132%204.118%209.605%204.235-.729-1.394-.957-2.615-.957-3.733%200-5.507%205.223-8.29%209.608-8.29%204.273%200%206.733%201.886%207.86%203.786%201.238%202.054%201.574%204.62%201.574%208.241%200%203.833.622%206.174%201.12%207.177.564%201.233%201.693%202.008%202.976%202.008%201.519%200%203.04-1.116%203.04-2.732%200-2.049-.79-2.94-1.796-3.665-.514-.334-.514-.507-.226-.892a3.01%203.01%200%20012.243-.997c1.857%200%203.826%201.67%203.826%204.39%200%204.286-4.557%205.958-7.869%205.958-1.075%200-3.086.996-6.18%202.61-3.316%201.716-7.579%203.458-11.29%203.458-6.737%200-10.448-5.73-10.448-8.849%200-3.5%201.742-5.114%204.608-6.292v-.119c-2.299-.667-5.835-2.005-8.983-4.615-.617.66-1.797%201.84-2.808%202.95%201.067.326%202.135%201.554%202.135%202.947%200%201.782-1.013%203.003-2.135%204.557-1.63%202.286-2.245%203.665-2.245%205.795%200%201.384.445%202.776%201.514%203.66.62.34.51.955-.112.9-3.084-.335-6.738-2.111-6.738-7.19%200-1.276.393-2.614.619-3.34.113-.44%200-.724-.563-.724-.391%200-1.286.39-1.573.724-.223.168-.56.168-.56-.334%200-4.23%204.322-7.186%207.02-7.288%201.625-1.436%202.695-2.44%203.983-3.884-2.808-2.569-4.94-6.297-4.94-10.917%200-6.067%204.156-9.233%206.907-9.233%201.687%200%202.304.994%202.475%202.111.506.337.728.724.84.999.224.668-.45.838-.618%201.165-.284-.549-.844-.883-1.968-.883-1.626%200-4.943%201.718-4.943%206.568%200%20.948.056%201.835.278%202.503l.118.002zm3.765-1.833c-1.291%200-2.81%201.057-2.81%204.786.504%201.111%201.345%202.228%202.243%203.115%201.856-2.005%202.474-3.889%202.474-5.281%200-1.563-.562-2.62-1.907-2.62z%22%20fill-rule%3D%22evenodd%22/%3E%3C/svg%3E"
const pubcraftShirleySVG = "data:image/svg+xml,%3Csvg%20fill%3D%22%235a2e38%22%20width%3D%22240%22%20height%3D%2260%22%20xmlns%3D%22http%3A//www.w3.org/2000/svg%22%3E%3Cg%20fill-rule%3D%22evenodd%22%3E%3Cpath%20d%3D%22M37%2032c0-1.292%202.896-7.5%209.5-7.5%208.5%200%2014%207.5%2013%2015-.868%206.509-6.5%2013.5-21%2013.5C29%2053%2014%2046.5%2014%2032S24.5%206.5%2049.708%207.74c17.04.839%2054.349%2018.753%2072.41%2027.76%2018.062%209.007%2024.934%2011.047%2029.882%2012%2011.5%202.216%2020.717-4.487%2020.717-13%200-3.21-2.821-10-11.217-10-3.62%200-4.5%202.435-4.5%203.5%200%20.5-.5.5-1%200s-.5-1.5-.5-2c0-2%203.363-4%206-4%2011.217%200%2017.5%209%2016%2016.5s-9%2015-22%2013.5-27.782-11.22-40.781-17.5c-13-6.28-57.942-30.04-77.719-21.65C22.5%2019%2022.661%2028.881%2022.661%2034.5c0%208.5%207.352%2017.225%2015.839%2017.354C48%2052%2055.134%2044.532%2055%2038.5%2054.825%2030.621%2050.444%2027%2045%2027s-7.5%204.424-7.5%205c0%20.576-.5%201-.5%200z%22/%3E%3Cpath%20d%3D%22M204.533%2028.164c0%201.292-2.897%207.5-9.5%207.5-8.5%200-14-7.5-13-15%20.868-6.508%206.5-13.5%2021-13.5%209.5%200%2024.5%206.5%2024.5%2021s-10.5%2025.5-35.708%2024.26c-17.04-.838-54.349-18.753-72.41-27.76-18.062-9.006-24.934-11.046-29.882-12-11.5-2.216-20.717%204.487-20.717%2013%200%203.21%202.821%2010%2011.217%2010%203.62%200%204.5-2.435%204.5-3.5%200-.5.5-.5%201%200s.5%201.5.5%202c0%202-3.363%204-6%204-11.217%200-17.5-9-16-16.5s9-15%2022-13.5%2027.782%2011.22%2040.781%2017.5c13%206.28%2057.942%2030.04%2077.719%2021.651%2014.5-6.15%2014.339-16.033%2014.339-21.65%200-8.5-7.352-17.225-15.84-17.355-9.5-.146-16.633%207.322-16.5%2013.354.176%207.88%204.557%2011.5%2010%2011.5%205.445%200%207.5-4.424%207.5-5%200-.576.5-1%20.5%200z%22/%3E%3C/g%3E%3C/svg%3E"
const pubcraftGradientRuleSVG = "data:image/svg+xml,%3Csvg%20width%3D%22576%22%20height%3D%2265%22%20xmlns%3D%22http%3A//www.w3.org/2000/svg%22%3E%3Cdefs%3E%3ClinearGradient%20x1%3D%220%25%22%20y1%3D%2250%25%22%20x2%3D%22100%25%22%20y2%3D%2250%25%22%20id%3D%22a%22%3E%3Cstop%20stop-color%3D%22%23FFF%22%20offset%3D%220%25%22/%3E%3Cstop%20stop-color%3D%22%23999%22%20offset%3D%2220%25%22/%3E%3Cstop%20offset%3D%2250%25%22/%3E%3Cstop%20stop-color%3D%22%23999%22%20offset%3D%2280%25%22/%3E%3Cstop%20stop-color%3D%22%23FFF%22%20offset%3D%22100%25%22/%3E%3C/linearGradient%3E%3C/defs%3E%3Cpath%20d%3D%22M0%200h576v3H0z%22%20transform%3D%22translate%280%2031%29%22%20fill%3D%22url%28%23a%29%22%20fill-rule%3D%22evenodd%22/%3E%3C/svg%3E"

// --------------------------------------------------- separatori di scena

// Ornamenti per le interruzioni di scena (*** / --- nel markdown → <hr>).
// "" = asterischi classici.
var sceneBreaks = []struct{ ID, Name, CSS string }{
	{"asterischi", "Asterischi (* * *)", `
hr { border: none; margin: 2em 0; text-align: center; }
hr::after { content: "* * *"; display: block; letter-spacing: .6em; color: #1c1a17; font-size: 1em; }
hr + p, hr.sb + p { text-indent: 0; }`},
	{"fleuron", "Fleuron (svirgolata)", `
hr { border: none; margin: 2em 0; }
hr::after { content: ""; display: block; width: 7em; height: 24px; margin: 0 auto; background: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 120 30'%3E%3Cpath d='M6 16 C 16 4 30 4 38 16 C 44 25 34 28 30 22 C 26 15 40 8 60 16 C 80 24 96 8 114 16' fill='none' stroke='%231c1a17' stroke-width='1.6' stroke-linecap='round'/%3E%3C/svg%3E") no-repeat center / contain; }
hr + p, hr.sb + p { text-indent: 0; }`},
	{"losanga", "Losanga", `
hr { border: none; margin: 2em 0; text-align: center; }
hr::after { content: "\25c7"; display: block; color: #1c1a17; font-size: 1.05em; }
hr + p, hr.sb + p { text-indent: 0; }`},
	{"linea", "Linea con rombo", `
hr { border: none; border-top: 1px solid #b9b2a4; margin: 2.2em 5em; }
hr::after { content: "\25c6"; display: block; width: 3em; margin: -0.72em auto 0; background: #fffdf8; text-align: center; color: #1c1a17; font-size: .75em; }
@media print { hr::after { background: #fff; } }
hr + p, hr.sb + p { text-indent: 0; }`},
}

func sceneBreakCSSFor(id string) (string, bool) {
	if id == "" {
		id = "asterischi"
	}
	for _, s := range sceneBreaks {
		if s.ID == id {
			return s.CSS, true
		}
	}
	return "", false
}

func apiSceneBreakCSS(w http.ResponseWriter, r *http.Request) {
	css, ok := sceneBreakCSSFor(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "ornamento sconosciuto", 404)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Write([]byte(css))
}

func apiSetSceneBreak(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SceneBreak string `json:"scenebreak"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	if _, ok := sceneBreakCSSFor(req.SceneBreak); !ok {
		jsonErr(w, 400, "Ornamento sconosciuto: "+req.SceneBreak)
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b.SceneBreak = req.SceneBreak
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

// Preset tipografici professionali. Ogni preset è un
// override CSS completo e armonico: vale sia per print.html (selettori .chapter)
// sia per l'anteprima dell'editor (selettori .preview).
type StylePreset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	CSS  string `json:"-"`
}

var stylePresets = []StylePreset{
	{ID: "classic", Name: "Classic (Kindred / Ornato)", CSS: `
.chapter, .preview {
  color: #1a1815;
  line-height: 1.62;
}
.chapter h2, .preview .chtitle {
  font-family: "Palatino", "Palatino Linotype", "Book Antiqua", Georgia, serif;
  font-size: 1.35em;
  font-weight: normal;
  text-align: center;
  text-transform: uppercase;
  letter-spacing: .15em;
  font-variant: normal;
  margin: 1.8em auto .3em;
  line-height: 1.45;
  color: #1a1815;
}
.chapter h2::after, .preview .chtitle::after {
  content: "";
  display: block;
  width: 78px;
  height: 26px;
  margin: .85em auto 1.8em;
  background: url("` + pubcraftSwashSVG + `") no-repeat center / contain;
}
.chapter h3, .preview h2 {
  font-family: "Palatino", "Palatino Linotype", Georgia, serif;
  text-align: center;
  text-transform: uppercase;
  letter-spacing: .14em;
  font-weight: normal;
  font-size: .95em;
  margin: 2.5em auto 1.1em;
  color: #1a1815;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "Great Vibes", "Apple Chancery", cursive, Georgia, serif;
  font-size: 3.9em;
  font-weight: normal;
  font-style: normal;
  float: left;
  line-height: .66;
  margin-top: .04em;
  margin-bottom: -.06em;
  margin-right: .13em;
  color: #1a1815;
}`},
	{ID: "oxford", Name: "Oxford (Classico Accademico)", CSS: `
.chapter, .preview {
  color: #1c1917;
  line-height: 1.68;
}
.chapter h2, .preview .chtitle {
  font-family: "Cormorant SC", "Cormorant", Garamond, serif;
  font-size: 1.48em;
  font-weight: 600;
  text-align: center;
  text-transform: uppercase;
  letter-spacing: .18em;
  margin: 1.9em auto .3em;
  line-height: 1.4;
  color: #1c1917;
}
.chapter h2::after, .preview .chtitle::after {
  content: "";
  display: block;
  width: 48px;
  height: 24px;
  margin: .8em auto 1.8em;
  background: url("` + pubcraftFellFlowerSVG + `") no-repeat center / contain;
}
.chapter h3, .preview h2 {
  font-family: "Cormorant", Garamond, serif;
  text-align: center;
  font-style: italic;
  font-weight: normal;
  font-size: 1.15em;
  margin: 2.2em auto 1em;
  letter-spacing: .03em;
  color: #3f3933;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "Cormorant", Garamond, serif;
  font-size: 3.8em;
  font-weight: 600;
  font-style: normal;
  float: left;
  line-height: .74;
  margin-top: .06em;
  margin-bottom: -.04em;
  margin-right: .12em;
  color: #1c1917;
}`},
	{ID: "meridian", Name: "Meridian (Prestigio Storico)", CSS: `
.chapter, .preview {
  color: #171614;
  line-height: 1.65;
}
.chapter h2, .preview .chtitle {
  font-family: "Baskerville", "Times New Roman", serif;
  font-size: 1.4em;
  font-weight: normal;
  text-align: center;
  text-transform: uppercase;
  letter-spacing: .18em;
  margin: 2em auto .3em;
  color: #171614;
}
.chapter h2::after, .preview .chtitle::after {
  content: "";
  display: block;
  width: 76px;
  height: 8px;
  margin: .9em auto 1.9em;
  background: url("` + pubcraftGradientRuleSVG + `") no-repeat center / contain;
}
.chapter h3, .preview h2 {
  font-family: "Baskerville", "Times New Roman", serif;
  text-align: center;
  font-style: italic;
  font-weight: normal;
  font-size: 1.12em;
  margin: 2.2em auto .9em;
  color: #3b3731;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "Cinzel Decorative", "Cinzel", "Baskerville", serif;
  font-size: 3.7em;
  font-weight: normal;
  font-style: normal;
  float: left;
  line-height: .72;
  margin-top: .06em;
  margin-bottom: -.04em;
  margin-right: .14em;
  color: #171614;
}`},
	{ID: "whisper", Name: "Whisper (Narrativa Intima)", CSS: `
.chapter, .preview {
  color: #211e1a;
  line-height: 1.74;
}
.chapter h2, .preview .chtitle {
  font-family: Georgia, serif;
  font-size: 1.35em;
  font-weight: normal;
  text-align: center;
  letter-spacing: .12em;
  text-transform: uppercase;
  margin: 2.2em auto .3em;
  color: #211e1a;
}
.chapter h2::after, .preview .chtitle::after {
  content: "";
  display: block;
  width: 34px;
  height: 30px;
  margin: .85em auto 1.8em;
  background: url("` + pubcraftHederaSVG + `") no-repeat center / contain;
}
.chapter h3, .preview h2 {
  font-family: Georgia, serif;
  font-style: italic;
  font-weight: normal;
  font-size: 1.05em;
  text-align: center;
  margin: 2.2em auto 1.1em;
  color: #554e44;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "Mrs Saint Delafield", cursive, Georgia, serif;
  font-size: 4.8em;
  font-weight: normal;
  font-style: normal;
  float: left;
  line-height: .58;
  margin-top: .15em;
  margin-bottom: -.12em;
  margin-right: .15em;
  color: #211e1a;
}`},
	{ID: "decorum", Name: "Decorum (Art Déco / Noir)", CSS: `
.chapter, .preview {
  color: #151413;
  line-height: 1.66;
}
.chapter h2, .preview .chtitle {
  font-family: "Bodoni Moda", "Didot", serif;
  font-size: 1.55em;
  font-weight: 500;
  text-align: center;
  text-transform: uppercase;
  letter-spacing: .26em;
  margin: 2.2em auto .4em;
  color: #151413;
}
.chapter h2::after, .preview .chtitle::after {
  content: "◇   ◆   ◇";
  display: block;
  text-align: center;
  font-size: .8em;
  letter-spacing: .35em;
  color: #7a6850;
  margin: .8em auto 1.8em;
}
.chapter h3, .preview h2 {
  font-family: "Bodoni Moda", "Didot", serif;
  font-style: italic;
  font-weight: normal;
  font-size: 1.1em;
  text-align: center;
  margin: 2.2em auto 1em;
  color: #3d3832;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "Bodoni Moda", "Didot", serif;
  font-size: 3.7em;
  font-weight: 500;
  font-style: normal;
  float: left;
  line-height: .75;
  margin-top: .05em;
  margin-bottom: -.05em;
  margin-right: .12em;
  color: #151413;
}`},
	{ID: "directive", Name: "Directive (Tech & Business)", CSS: `
.chapter, .preview {
  color: #181818;
  line-height: 1.62;
}
.chapter h2, .preview .chtitle {
  font-family: "Montserrat", -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
  font-size: 1.45em;
  font-weight: 700;
  text-align: left;
  text-transform: uppercase;
  letter-spacing: .08em;
  margin: 2.4em 0 .3em;
  color: #111;
}
.chapter h2::after, .preview .chtitle::after {
  content: "";
  display: block;
  width: 44px;
  height: 3px;
  background: #111;
  margin: .7em 0 1.6em 0;
}
.chapter h3, .preview h2 {
  font-family: "Montserrat", sans-serif;
  font-weight: 600;
  font-size: 1.05em;
  text-align: left;
  text-transform: uppercase;
  letter-spacing: .06em;
  margin: 2em 0 .8em;
  color: #444;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "Montserrat", -apple-system, sans-serif;
  font-size: 3.2em;
  font-weight: 700;
  font-style: normal;
  float: left;
  line-height: .74;
  margin-top: .08em;
  margin-bottom: -.04em;
  margin-right: .14em;
  color: #111;
}`},
	{ID: "romantico", Name: "Romantico (Flourish Calligrafico)", CSS: `
.chapter, .preview {
  color: #1c1819;
  line-height: 1.65;
}
.chapter h2, .preview .chtitle {
  font-family: "Palatino", "Book Antiqua", serif;
  font-size: 1.4em;
  font-weight: normal;
  text-align: center;
  font-variant: small-caps;
  letter-spacing: .12em;
  margin: 1.9em auto .3em;
  color: #1c1819;
}
.chapter h2::after, .preview .chtitle::after {
  content: "";
  display: block;
  width: 86px;
  height: 22px;
  margin: .85em auto 1.8em;
  background: url("` + pubcraftShirleySVG + `") no-repeat center / contain;
}
.chapter h3, .preview h2 {
  font-family: "Palatino", "Book Antiqua", serif;
  text-align: center;
  font-style: italic;
  font-weight: normal;
  font-size: 1.12em;
  margin: 2em auto .8em;
  color: #4a2832;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "Great Vibes", cursive, Georgia, serif;
  font-size: 3.8em;
  font-weight: normal;
  font-style: normal;
  float: left;
  line-height: .68;
  margin-top: .04em;
  margin-bottom: -.06em;
  margin-right: .12em;
  color: #5a2e38;
}`},
	{ID: "editoriale", Name: "Editoriale (Grandi Romanzi)", CSS: `
.chapter, .preview {
  color: #1a1816;
  line-height: 1.68;
}
.chapter h2, .preview .chtitle {
  font-family: "Cormorant", Garamond, serif;
  font-size: 2.5em;
  font-style: italic;
  font-weight: normal;
  text-align: center;
  letter-spacing: -.01em;
  margin: 1.4em auto .2em;
  line-height: 1.15;
  color: #1a1816;
}
.chapter h2::after, .preview .chtitle::after {
  content: none;
}
.chapter h3, .preview h2 {
  text-align: center;
  font-variant: small-caps;
  text-transform: uppercase;
  letter-spacing: .16em;
  font-weight: normal;
  font-size: 1.02em;
  margin: 2.4em auto 1em;
  color: #443e38;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "Cormorant", Garamond, serif;
  font-size: 3.8em;
  font-style: italic;
  font-weight: normal;
  float: left;
  line-height: .78;
  margin-top: .04em;
  margin-right: .12em;
  color: #1a1816;
}`},
	{ID: "racconto", Name: "Racconto (Vintage / Macchina da Scrivere)", CSS: `
.chapter, .preview {
  color: #22201e;
  line-height: 1.65;
}
.chapter h2, .preview .chtitle {
  font-family: "American Typewriter", monospace;
  font-size: 1.45em;
  font-weight: 500;
  text-align: center;
  text-transform: uppercase;
  letter-spacing: .08em;
  margin: 2em auto .4em;
  color: #22201e;
}
.chapter h2::after, .preview .chtitle::after {
  content: "·   ·   ·";
  display: block;
  text-align: center;
  font-size: 1.1em;
  letter-spacing: .35em;
  color: #8a6d3b;
  margin: .6em auto 1.6em;
}
.chapter h3, .preview h2 {
  font-family: "American Typewriter", monospace;
  text-align: left;
  font-size: 1.05em;
  font-weight: 600;
  margin: 1.8em 0 .6em;
  color: #333;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: "American Typewriter", monospace;
  font-size: 3.1em;
  font-weight: 600;
  float: left;
  line-height: .8;
  margin-top: .08em;
  margin-right: .14em;
  color: #22201e;
}`},
	{ID: "classico", Name: "Classico (Aldino Rinascimentale)", CSS: `
.chapter, .preview {
  color: #1a1815;
  line-height: 1.66;
}
.chapter h2, .preview .chtitle {
  font-size: 1.4em;
  font-weight: normal;
  text-align: center;
  font-variant: small-caps;
  letter-spacing: .12em;
  margin: 2em auto .4em;
  color: #1a1815;
}
.chapter h2::after, .preview .chtitle::after {
  content: "⁂";
  display: block;
  text-align: center;
  font-size: 1em;
  color: #7a6850;
  margin: .6em auto 1.6em;
}
.chapter h3, .preview h2 {
  font-style: italic;
  font-weight: normal;
  font-size: 1.1em;
  text-align: center;
  margin: 2.2em auto .8em;
  color: #3a342c;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: Garamond, Georgia, serif;
  font-size: 3.5em;
  font-weight: normal;
  font-style: normal;
  float: left;
  line-height: .78;
  margin-top: .05em;
  margin-right: .11em;
  color: #1a1815;
}`},
	{ID: "moderno", Name: "Moderno (Swiss Clean)", CSS: `
.chapter, .preview {
  color: #111;
  line-height: 1.62;
}
.chapter h2, .preview .chtitle {
  font-family: -apple-system, "Helvetica Neue", sans-serif;
  font-size: 1.65em;
  font-weight: 600;
  text-align: left;
  letter-spacing: -.02em;
  margin: 2.4em 0 .6em;
  color: #111;
}
.chapter h2::after, .preview .chtitle::after { content: none; }
.chapter h3, .preview h2 {
  font-family: -apple-system, "Helvetica Neue", sans-serif;
  font-weight: 600;
  text-align: left;
  font-size: 1.12em;
  margin: 1.8em 0 .5em;
  color: #222;
}
.chapter p, .preview p {
  text-align: left;
  hyphens: none;
  margin: 0 0 .8em;
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-family: -apple-system, "Helvetica Neue", sans-serif;
  font-size: 3.3em;
  font-weight: 700;
  float: left;
  line-height: .75;
  margin-top: .06em;
  margin-right: .12em;
  color: #111;
}`},
	{ID: "essenziale", Name: "Essenziale (Nordic Minimal)", CSS: `
.chapter, .preview {
  color: #262421;
  line-height: 1.7;
}
.chapter h2, .preview .chtitle {
  font-size: 1.35em;
  font-weight: 400;
  text-align: center;
  letter-spacing: .08em;
  text-transform: uppercase;
  margin: 2.4em auto .5em;
  color: #262421;
}
.chapter h2::after, .preview .chtitle::after {
  content: "";
  display: block;
  width: 28px;
  height: 1px;
  background: #999;
  margin: .8em auto 1.8em;
}
.chapter h3, .preview h2 {
  font-weight: normal;
  font-style: italic;
  font-size: 1.05em;
  text-align: center;
  margin: 1.8em auto .6em;
  color: #666;
}
.chapter p, .preview p {
  text-align: justify;
  hyphens: auto;
  text-indent: 1.5em;
  margin: 0 0 .5em;
}
.chapter p.noindent, .chapter h2 + p, .chapter h3 + p,
.preview p.first-para, .preview p:first-of-type {
  text-indent: 0;
}
.chapter .dropcap, .preview .dropcap {
  font-size: 3.2em;
  font-weight: normal;
  float: left;
  line-height: .78;
  margin-top: .04em;
  margin-right: .1em;
  color: #262421;
}`},
}

const commonTypographyCSS = `
/* Incipit in Maiuscoletto d'apertura (Penguin Classics / Oxford / Adelphi) */
.chapter .first-phrase, .preview .first-phrase {
  font-variant: small-caps;
  font-feature-settings: "smcp", "c2sc";
  letter-spacing: .06em;
  font-weight: 500;
}

/* Stili Front/Back Matter condivisi */
.dedication, .preview.preview-dedication {
  text-align: center !important;
  font-style: italic;
  padding-top: 18vh !important;
}
.dedication h2, .preview.preview-dedication .chtitle { display: none !important; }
.dedication p, .preview.preview-dedication p {
  text-align: center !important;
  text-indent: 0 !important;
  margin-bottom: 1em !important;
  font-size: 1.05em;
  line-height: 1.8 !important;
}

.epigraph, .preview.preview-epigraph {
  padding-top: 15vh !important;
  max-width: 80% !important;
  margin-left: auto !important;
  margin-right: auto !important;
  font-style: italic;
}
.epigraph h2, .preview.preview-epigraph .chtitle { display: none !important; }
.epigraph p, .preview.preview-epigraph p {
  text-indent: 0 !important;
  text-align: justify !important;
  margin-bottom: 0.8em !important;
}
.epigraph p:last-of-type, .preview.preview-epigraph p:last-of-type {
  text-align: right !important;
  font-style: normal !important;
  margin-top: 1.2em !important;
}

.about-author, .preview.preview-about-author {
  margin-top: 2em;
}
.about-author figure img, .preview.preview-about-author img {
  max-width: 150px;
  max-height: 150px;
  border-radius: 50%;
  display: block;
  margin: 1.2em auto;
  object-fit: cover;
  box-shadow: 0 2px 6px rgba(0,0,0,0.15);
}
`

// cssFor: CSS di un preset. "custom" = file style.css nella cartella del vault.
func cssFor(id string) (string, bool) {
	if id == "pubcraft" {
		id = "classic"
	}
	if id == "custom" {
		vDir := getVaultDir()
		if vDir != "" {
			if data, err := os.ReadFile(filepath.Join(vDir, "style.css")); err == nil {
				return string(data) + "\n" + commonTypographyCSS, true
			}
		}
		return "", false
	}
	for _, s := range stylePresets {
		if s.ID == id {
			var fontsPrefix string
			switch id {
			case "classic":
				fontsPrefix = getFontFace("Great Vibes", "GreatVibes-Regular.ttf", "normal", "400")
			case "oxford":
				fontsPrefix = getFontFace("Cormorant", "Cormorant-SemiBold.ttf", "normal", "600", "700") +
					getFontFace("Cormorant SC", "CormorantSC-SemiBold.ttf", "normal", "600", "700")
			case "meridian":
				fontsPrefix = getFontFace("Cinzel Decorative", "CinzelDecorative-Regular.ttf", "normal", "400")
			case "whisper":
				fontsPrefix = getFontFace("Mrs Saint Delafield", "MrsSaintDelafield-Regular.ttf", "normal", "400")
			case "decorum":
				fontsPrefix = getFontFace("Bodoni Moda", "BodoniModa_18pt-Medium.ttf", "normal", "400", "500", "600")
			case "directive":
				fontsPrefix = getFontFace("Montserrat", "Montserrat-Bold.ttf", "normal", "600", "700")
			case "romantico":
				fontsPrefix = getFontFace("Great Vibes", "GreatVibes-Regular.ttf", "normal", "400")
			case "editoriale":
				fontsPrefix = getFontFace("Cormorant", "Cormorant-SemiBold.ttf", "normal", "600", "700")
			}
			return fontsPrefix + s.CSS + "\n" + commonTypographyCSS, true
		}
	}
	return "", false
}

func apiStyles(w http.ResponseWriter, r *http.Request) {
	list := make([]map[string]string, 0, len(stylePresets)+1)
	for _, s := range stylePresets {
		list = append(list, map[string]string{"id": s.ID, "name": s.Name})
	}
	if vDir := getVaultDir(); vDir != "" && fileExists(filepath.Join(vDir, "style.css")) {
		list = append(list, map[string]string{"id": "custom", "name": "Personalizzato (style.css nel vault)"})
	}
	writeJSON(w, map[string]any{"styles": list})
}

func apiStyleCSS(w http.ResponseWriter, r *http.Request) {
	css, ok := cssFor(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "stile sconosciuto", 404)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Write([]byte(css))
}

func apiSetStyle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Style string `json:"style"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	if req.Style != "" && req.Style != "classico" {
		if _, ok := cssFor(req.Style); !ok {
			jsonErr(w, 400, "Stile sconosciuto: "+req.Style)
			return
		}
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b.Style = req.Style
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

func apiSetOpening(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Opening string `json:"opening"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	switch req.Opening {
	case "", "dropcap", "smallcaps", "none":
		// ok
	default:
		jsonErr(w, 400, "Stile di apertura non valido: "+req.Opening)
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b.Opening = req.Opening
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

func apiSetChapterStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChapterStart string `json:"chapterstart"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	switch req.ChapterStart {
	case "", "any", "right":
		// ok: "" e "any" sono il default (capitoli su qualsiasi pagina)
	default:
		jsonErr(w, 400, "chapterstart non valido: "+req.ChapterStart+" (atteso right oppure any)")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b.ChapterStart = req.ChapterStart
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

func apiSetRunningHeads(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RunningHeads bool `json:"runningheads"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b.RunningHeads = req.RunningHeads
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

func apiSetFrontMatterNumbers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FrontMatterNumbers string `json:"frontmatternumbers"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	switch req.FrontMatterNumbers {
	case "", "none", "roman":
		// ok: "" e "none" sono il default (numerazione continua attuale)
	default:
		jsonErr(w, 400, "frontmatternumbers non valido: "+req.FrontMatterNumbers+" (atteso roman oppure none)")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b.FrontMatterNumbers = req.FrontMatterNumbers
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "book": b})
}
